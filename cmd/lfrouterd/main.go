// lfrouterd owns protected router state and coordinates the private Mihomo
// core, v2board subscription protocol, LAN management UI, and release update.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"router-lfexp/internal/autorefresh"
	"router-lfexp/internal/brand"
	"router-lfexp/internal/configbuilder"
	"router-lfexp/internal/controller"
	"router-lfexp/internal/coreclient"
	"router-lfexp/internal/device"
	"router-lfexp/internal/devmode"
	"router-lfexp/internal/diag"
	"router-lfexp/internal/firewall"
	"router-lfexp/internal/hostenv"
	"router-lfexp/internal/lanaddr"
	"router-lfexp/internal/lifecycle"
	"router-lfexp/internal/manager"
	"router-lfexp/internal/netsafe"
	"router-lfexp/internal/orchestrator"
	"router-lfexp/internal/pathguard"
	"router-lfexp/internal/safelog"
	"router-lfexp/internal/selftest"
	"router-lfexp/internal/state"
	"router-lfexp/internal/telemetry"
	"router-lfexp/internal/trust"
	"router-lfexp/internal/updater"
	"router-lfexp/internal/v2board"
	"router-lfexp/internal/web"
)

// version 是路由器客户端的构建版本。**默认值必须与仓库根目录的 VERSION 文件一致**
// （由 cmd/lfrouterd/version_test.go 守着），发布时再用 ldflags 覆盖：
//
//	-X main.version=$(cat VERSION)
//
// 官方发布脚本 scripts/build-release.sh 用同一个 $VERSION 同时给路由端与内核端
// 注入，所以两者应当始终相等。
//
// ⚠️ 不要在这里填提交哈希之类的非语义版本：面板会用 EffectiveVersion（取
// 「构建版本」与「面板最低版本」的较大者）上报版本，而 parseSemver 对没有点号
// 的字符串会解析成 0.0.0，于是上报值直接变成面板的最低版本，构建版本谁也看不到。
var version = "1.0.34"

// 面板/更新链路共用的出站 HTTP 客户端（见 applyNetworkPolicy）。nil 表示
// 使用各包内置的默认客户端（系统根证书）。
var (
	panelHTTP    *http.Client // v2board 面板 API/订阅/门户
	bootstrapFor *http.Client // 品牌 OSS 远程配置/logo 缓存
	releaseHTTP  *http.Client // updater 脚本/manifest/资产下载
)

// applyNetworkPolicy 应用部署级网络策略（runtime.env）：
//
//   - REQUIRE_HTTPS（默认 0）：开启后面板 API、订阅、OSS 配置与更新链路的
//     地址必须是 https。面板与升级地址迁移 https 后打开；仍为 http 时保持
//     关闭即可，传输真实性由前置 Ed25519 验签保证（internal/updater）。
//   - 证书目录里的 LF.PEM（双根 bundle，含 dot-ca CA）合并进 TLS 根：迁移
//     https 后自有 CA 签发的面板/升级证书照常通过校验，无需关闭验证。
func applyNetworkPolicy(certificateDir string, logger *safelog.Logger) {
	requireHTTPS := envBoolDefault("REQUIRE_HTTPS", false)
	v2board.SetRequireHTTPS(requireHTTPS)
	brand.SetRequireHTTPS(requireHTTPS)
	updater.SetRequireHTTPS(requireHTTPS)
	build := func(timeout time.Duration) *http.Client {
		client, err := trust.Client(certificateDir, timeout)
		if err != nil {
			logger.Info("trust_client_unavailable", map[string]string{"error": err.Error()})
			return nil
		}
		return client
	}
	panelHTTP = build(15 * time.Second)
	bootstrapFor = build(12 * time.Second)
	releaseHTTP = build(60 * time.Second)
	if requireHTTPS {
		logger.Info("require_https_enabled", map[string]string{"certificate_dir": certificateDir})
	}
}

// resolvedCABundleSource 给出随发布包携带的双根 CA bundle 路径：显式
// --ca-bundle-source 优先；否则按 release 布局取二进制同级目录的
// <prefix>/releases/<ver>/config/ca/LF.PEM（二进制在 .../bin/lfrouterd）。
func resolvedCABundleSource(explicit string) string {
	if explicit != "" {
		return explicit
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "..", "config", "ca", "LF.PEM")
}

// newUpdateRunner 构建一键更新执行器并注入带 LF.PEM 信任根的下载客户端。
func newUpdateRunner(releasePrefix, updateStateDir string) *updater.Runner {
	runner := updater.NewRunner(releasePrefix, updateStateDir)
	runner.SetHTTPClient(releaseHTTP)
	return runner
}

// Bound the web router daemon Go heap so it stays small on low-RAM devices.
// Env LFEXP_WEB_GOMEMLIMIT / LFEXP_WEB_GOGC override the conservative defaults.
func applyMemorySoftLimit() {
	limit := os.Getenv("LFEXP_WEB_GOMEMLIMIT")
	if limit == "" {
		limit = "32MiB"
	}
	if v, err := parseBytes(limit); err == nil && v > 0 {
		debug.SetMemoryLimit(v)
	}
	if gogc := os.Getenv("LFEXP_WEB_GOGC"); gogc != "" {
		if pct, err := strconv.Atoi(gogc); err == nil && pct > 0 {
			debug.SetGCPercent(pct)
		}
	} else {
		debug.SetGCPercent(50)
	}
}

// applyWebMemoryLimit applies persisted web-process memory tuning at runtime
// (SetMemoryLimit/SetGCPercent are live, no restart needed). Zero values keep
// the current configuration so install.sh/env defaults remain authoritative.
func applyWebMemoryLimit(memMB, gogc int) {
	if memMB > 0 {
		debug.SetMemoryLimit(int64(memMB) << 20)
	}
	if gogc > 0 {
		debug.SetGCPercent(gogc)
	}
}

// parseBytes accepts Go-style size strings ("32MiB", "64M") and returns bytes.
func parseBytes(s string) (int64, error) {
	v := strings.TrimSpace(s)
	mult := int64(1)
	switch {
	case strings.HasSuffix(v, "GiB"):
		mult, v = 1<<30, strings.TrimSuffix(v, "GiB")
	case strings.HasSuffix(v, "MiB"):
		mult, v = 1<<20, strings.TrimSuffix(v, "MiB")
	case strings.HasSuffix(v, "KiB"):
		mult, v = 1<<10, strings.TrimSuffix(v, "KiB")
	case strings.HasSuffix(v, "GB"):
		mult, v = 1<<30, strings.TrimSuffix(v, "GB")
	case strings.HasSuffix(v, "MB"):
		mult, v = 1<<20, strings.TrimSuffix(v, "MB")
	case strings.HasSuffix(v, "KB"):
		mult, v = 1<<10, strings.TrimSuffix(v, "KB")
	case strings.HasSuffix(v, "G"):
		mult, v = 1<<30, strings.TrimSuffix(v, "G")
	case strings.HasSuffix(v, "M"):
		mult, v = 1<<20, strings.TrimSuffix(v, "M")
	case strings.HasSuffix(v, "K"):
		mult, v = 1<<10, strings.TrimSuffix(v, "K")
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return 0, err
	}
	return n * mult, nil
}

// diagHeader 是诊断包的首行：定位「哪台设备、哪个版本、什么时候」。
// 不含任何硬件标识（设备 ID 由面板侧关联，不上报）。
func diagHeader(version string) string {
	host, _ := os.Hostname()
	return fmt.Sprintf("router-lfexp %s host=%s at=%s",
		version, host, time.Now().Format(time.RFC3339))
}

func main() {
	if os.Getenv("LFEXP_SKIP_MEM_LIMIT") != "1" {
		applyMemorySoftLimit()
	}
	dataDir := flag.String("data-dir", "/etc/router-lfexp", "protected router state directory")
	coreSocket := flag.String("core-socket", "", "local encrypted Mihomo configuration socket")
	applyStdin := flag.Bool("apply-stdin", false, "read a one-time Mihomo configuration from stdin and apply it")
	loginEmail := flag.String("login-email", "", "panel account email; password is read from stdin")
	applySaved := flag.Bool("apply-saved", false, "assemble and apply the encrypted saved subscription")
	outboundMode := flag.String("outbound-mode", "", "override local outbound mode: simple, split, or global")
	certificateDir := flag.String("certificate-dir", "/etc/router-lfexp/certs", "directory containing public LFExp CA files")
	caBundleSource := flag.String("ca-bundle-source", "", "release-bundled dual-root CA bundle to sync into --certificate-dir (empty = ../config/ca/LF.PEM next to the binary)")
	enableTProxy := flag.Bool("enable-tproxy", false, "enable IPv4 LAN TProxy and fake-ip DNS in the assembled configuration")
	tproxyPort := flag.Uint("tproxy-port", 7893, "TProxy listener port with --enable-tproxy")
	dnsPort := flag.Uint("dns-port", 7874, "fake-ip DNS listener port with --enable-tproxy")
	mixedPort := flag.Uint("mixed-port", 0, "core mixed http/socks port (0 = core default 7890); set when running a second instance")
	tproxyMark := flag.Uint("tproxy-mark", 0x2333, "nftables and policy-routing mark with --enable-tproxy")
	coreRoutingMark := flag.Uint("core-routing-mark", 0x2334, "Mihomo outbound socket mark with --enable-tproxy")
	enableIPv6 := flag.Bool("enable-ipv6", false, "enable IPv6 fake-ip and TProxy rules with --enable-tproxy")
	serveCore := flag.Bool("serve-core", false, "start and supervise the self-contained Mihomo core")
	coreBinary := flag.String("core-binary", "", "self-contained mihomo-lfexp binary for --serve-core")
	coreDataDir := flag.String("core-data-dir", "", "Mihomo runtime data directory for --serve-core")
	firewallScript := flag.String("firewall-script", "", "OpenWrt firewall script for --serve-core")
	lanInterface := flag.String("lan-interface", "", "LAN interface(s) to intercept, comma separated; empty = auto-detect")
	routeTable := flag.Uint("route-table", 233, "OpenWrt policy routing table for --enable-tproxy")
	ipv6RouteTable := flag.Uint("ipv6-route-table", 234, "OpenWrt IPv6 policy routing table with --enable-ipv6")
	clientIncludeIPv4 := flag.String("client-include-ipv4", "", "comma-separated IPv4/CIDR clients to proxy")
	clientExcludeIPv4 := flag.String("client-exclude-ipv4", "", "comma-separated IPv4/CIDR clients to bypass")
	clientIncludeIPv6 := flag.String("client-include-ipv6", "", "comma-separated IPv6/CIDR clients to proxy")
	clientExcludeIPv6 := flag.String("client-exclude-ipv6", "", "comma-separated IPv6/CIDR clients to bypass")
	webUI := flag.Bool("web-ui", false, "serve the direct LAN HTTP management UI")
	webPort := flag.Uint("web-port", 9090, "direct LAN HTTP management port with --web-ui")
	webListenAddress := flag.String("web-listen-address", "", "explicit non-loopback IPv4 address for --web-ui; required on generic Linux")
	controllerPort := flag.Uint("controller-port", 19090, "private localhost Mihomo Controller port")
	brandConfig := flag.String("brand-config", "", "brand configuration file (JSON) for multi-brand isolation and remote OSS config")
	selfCheck := flag.Bool("self-check", false, "verify a staged release before activation")
	updateManifest := flag.String("update-manifest", "", "release manifest URL")
	releasePrefix := flag.String("release-prefix", "/opt/router-lfexp", "versioned release root for update activation")
	rollback := flag.Bool("rollback", false, "restore the previous activated release")
	detectHost := flag.Bool("detect-host", false, "print the read-only host environment profile as JSON")
	flag.Parse()

	if *detectHost {
		profile, err := hostenv.Detect("/")
		if err != nil {
			fatal(err)
		}
		value, err := profile.JSON()
		if err != nil {
			fatal(err)
		}
		fmt.Println(string(value))
		return
	}
	if *selfCheck {
		if err := runSelfCheck(); err != nil {
			fatal(err)
		}
		return
	}
	if *rollback {
		if err := updater.Rollback(*releasePrefix); err != nil {
			fatal(err)
		}
		return
	}
	if *updateManifest != "" {
		if err := installUpdate(*releasePrefix, *updateManifest); err != nil {
			fatal(err)
		}
		return
	}

	// 处理品牌配置
	var brandSlug string
	var remoteConfigURLs []string
	var configKey string
	var localLogo string
	if *brandConfig != "" {
		bc, err := brand.LoadBrandConfig(*brandConfig)
		if err != nil {
			fatal(fmt.Errorf("load brand config: %w", err))
		}
		brandSlug = bc.ID
		remoteConfigURLs = bc.RemoteConfigURLs
		configKey = bc.ConfigKey
		// Packaged local logo wins: the brand icon stays fully offline and can
		// be replaced by placing a file next to the brand config.
		localLogo = brand.LocalLogoFile(*brandConfig, bc.Logo)

		// 品牌数据目录：路由器/项目安装（data-dir 含 router-lfexp 组件）时使用
		// 项目内的 brands/<slug> 子目录以通过 pathguard；桌面场景回退品牌 XDG 目录。
		if _, err := pathguard.ValidateDirectory(*dataDir); err == nil {
			brandDataDir := filepath.Join(*dataDir, "brands", brandSlug)
			// Core runtime data must stay inside the brand data directory —
			// 除非显式指定到 /tmp：小闪存设备的 tmp 模式把内核运行数据（geo/ASN
			// 规则库，真机实测 ASN.mmdb 8.7MB）一并放临时盘，否则会把 23MB 的
			// /data 写满（与内核本体一样，重启后重下）。
			if *coreDataDir != "" {
				if _, coreErr := pathguard.ValidateDirectory(*coreDataDir); coreErr == nil && !pathguard.IsTempPath(*coreDataDir) {
					*coreDataDir = filepath.Join(brandDataDir, "core")
				}
			}
			*dataDir = brandDataDir
		} else {
			if err := brand.EnsureDirectories(brandSlug); err != nil {
				fatal(fmt.Errorf("create brand directories: %w", err))
			}
			brandDataDir, err := brand.DataDir(brandSlug)
			if err != nil {
				fatal(fmt.Errorf("get brand data dir: %w", err))
			}
			*dataDir = brandDataDir
		}
	}

	store, err := state.Open(*dataDir)
	if err != nil {
		fatal(err)
	}
	current, err := store.LoadOrInit()
	if err != nil {
		fatal(err)
	}
	// 构建版本 `version` 只读：不再按面板最低版本改写。
	// 改写会把 UI 显示的版本号与上报版本一起顶到面板最低值，从此无法判断设备
	// 上真正跑的是哪次构建（历史坑）。面板门禁由 v2board.Client 在 UA /
	// device_app_version 两个字段上单独取「有效版本」处理，见 serveCoreProcess。
	// 诊断采集：日志在写 stderr 的同时进环形缓冲（拿到的已经是 safelog 打过码的行）。
	// 只在面板开关的租约内才会被上报，见 internal/diag。
	logger := safelog.New(io.MultiWriter(os.Stderr, diag.DefaultCollector()))
	// 双根 CA bundle 随发布包携带：换根/加根之后必须能落到已部署的设备。老逻辑只在
	// 安装时拷一次，升级/重装都不更新信任根；这里按内容比对刷新（源缺失 = 老包，
	// 什么都不做），详见 internal/trust.RefreshBundle。
	if source := resolvedCABundleSource(*caBundleSource); source != "" {
		if changed, err := trust.RefreshBundle(*certificateDir, source); err != nil {
			logger.Info("ca_bundle_refresh_failed", map[string]string{"error": err.Error(), "source": source})
		} else if changed {
			logger.Info("ca_bundle_refreshed", map[string]string{"certificate_dir": *certificateDir})
		}
	}
	applyNetworkPolicy(*certificateDir, logger)

	if *brandConfig != "" {
		logger.Info("brand_config_loaded", map[string]string{
			"brand":    brandSlug,
			"data_dir": *dataDir,
			"oss_urls": fmt.Sprintf("%d", len(remoteConfigURLs)),
		})
	}

	// DoH 阻断（ENABLE_DOH_BLOCK，默认开）：客户端启用加密 DNS（Chrome/Edge 的
	// 「安全 DNS」）会绕过内核 fake-ip，使域名分流规则全部失效（退化为按 IP
	// 匹配 / Match 兜底）。只阻断 DoH 域名，不涉及 DoT(853)，也不封任何 IP。
	// QUIC 阻断（ENABLE_QUIC_BLOCK，默认开）：阻断 UDP 443，迫使客户端回落
	// TCP/TLS，避免 UDP 流在 TCP 隧道内造成队头阻塞；不涉及 DoT(853)/DoQ，
	// TCP 443 与任何 IP 均不受影响。两者都可用 =0 关闭。
	transparent, err := transparentOptions(*enableTProxy, *tproxyPort, *dnsPort, *mixedPort, *tproxyMark, *coreRoutingMark, *enableIPv6,
		envBoolDefault("ENABLE_DOH_BLOCK", true), envBoolDefault("ENABLE_QUIC_BLOCK", true))
	if err != nil {
		fatal(err)
	}

	if strings.TrimSpace(*loginEmail) != "" {
		if err := loginAndRefresh(store, current, logger, remoteConfigURLs, configKey, *loginEmail); err != nil {
			fatal(err)
		}
		return
	}
	if *applySaved {
		if err := applySavedSubscription(store, current, logger, *coreSocket, *outboundMode, *certificateDir, transparent, *controllerPort); err != nil {
			fatal(err)
		}
		return
	}
	if *serveCore {
		// Brand icon is fully offline: always keep the packaged local logo in
		// the protected data dir (idempotent), independent of OSS state, so the
		// Web UI never needs to fetch the icon from the network.
		if localLogo != "" {
			if cached, logoErr := brand.CacheLogo(context.Background(), store.Dir(), localLogo, bootstrapFor); logoErr == nil && cached != "" && cached != current.Site.Logo {
				current.Site.Logo = cached
				if err := store.Save(current); err != nil {
					logger.Info("brand_logo_save_failed", map[string]string{"error": err.Error()})
				}
			}
		}
		// Refresh OSS metadata while the saved site is missing any of it (fresh
		// install, or upgraded from an older state without minimum_version /
		// userAgents). The UA preset and minimum version are what the panel
		// version gate checks, so they must be present before login.
		needsMetadataRefresh := len(current.Site.APISites) == 0 || len(current.Site.UserAgents) == 0 || current.Site.MinimumVersion == "" || (current.Site.MinLatencyMs == "" && current.Site.LatencyReducePct == "")
		if *brandConfig != "" && needsMetadataRefresh {
			// Brand site is not initialized yet (fresh install or Web-first
			// bootstrap). Fetch the remote OSS configuration so the login page
			// can display the brand name/logo and guest-config works; a failed
			// fetch is non-fatal (brand name falls back to the JSON values).
			bc, err := brand.LoadBrandConfig(*brandConfig)
			if err != nil {
				fatal(fmt.Errorf("load brand config: %w", err))
			}
			if len(bc.RemoteConfigURLs) > 0 {
				remoteConfig, fetchErr := brand.FetchRemoteConfig(context.Background(), bc, bootstrapFor)
				if fetchErr != nil {
					logger.Info("brand_remote_config_unavailable", map[string]string{"error": fetchErr.Error()})
				} else {
					site := current.Site
					site.APISites = remoteConfig.Domain
					site.SiteName = remoteConfig.SiteName["en"]
					site.SiteNameZh = remoteConfig.SiteName["zh"]
					site.MinimumVersion = remoteConfig.MinimumVersion
					site.UserAgents = toUserAgentPresets(remoteConfig.UserAgents)
					site.MinLatencyMs = remoteConfig.MinLatencyMs
					site.LatencyReducePct = remoteConfig.LatencyReducePct
					if site.SiteName == "" {
						site.SiteName = remoteConfig.SiteName["zh"]
					}
					// Packaged local logo is preferred (fully offline); only when
					// absent do we fetch the remote logo once and cache it locally.
					if localLogo != "" {
						if cached, logoErr := brand.CacheLogo(context.Background(), store.Dir(), localLogo, bootstrapFor); logoErr == nil && cached != "" {
							site.Logo = cached
						}
					} else {
						site.Logo = remoteConfig.Logo
						if cached, logoErr := brand.CacheLogo(context.Background(), store.Dir(), remoteConfig.Logo, bootstrapFor); logoErr == nil && cached != "" {
							site.Logo = cached
						}
					}
					if len(site.APISites) > 0 {
						current.Site = site
						if err := store.Save(current); err != nil {
							logger.Info("brand_site_save_failed", map[string]string{"error": err.Error()})
						}
					}
				}
			}
			// Ensure brand display metadata is present even without OSS access.
			if current.Site.SiteName == "" && bc.NameEn != "" {
				current.Site.SiteName = bc.NameEn
				current.Site.SiteNameZh = bc.NameZh
				if localLogo != "" {
					if cached, logoErr := brand.CacheLogo(context.Background(), store.Dir(), localLogo, bootstrapFor); logoErr == nil && cached != "" {
						current.Site.Logo = cached
					}
				} else {
					current.Site.Logo = bc.Logo
				}
				if err := store.Save(current); err != nil {
					logger.Info("brand_meta_save_failed", map[string]string{"error": err.Error()})
				}
			}
		}
		// The LAN interface is detected instead of configured so a NIC or bridge
		// rename (eth0 / enp1s0 / br-lan) cannot silently disable interception;
		// an explicit value always wins, and a comma-separated list supports
		// multi-segment LANs.
		lanInterfaces := strings.TrimSpace(*lanInterface)
		if lanInterfaces == "" {
			detected, detectErr := lanaddr.LANInterfaces()
			if detectErr != nil {
				fatal(detectErr)
			}
			lanInterfaces = strings.Join(detected, ",")
			logger.Info("lan_interfaces_detected", map[string]string{"interfaces": lanInterfaces})
		}
		// Device policy: what the operator saved in the web UI wins; the
		// install-time flags stay as a fallback for scripted deployments.
		clientAllow := appendFlagEntries(nil, *clientIncludeIPv4, *clientIncludeIPv6)
		clientBlock := appendFlagEntries(nil, *clientExcludeIPv4, *clientExcludeIPv6)
		if len(current.Runtime.ClientAllow) > 0 || len(current.Runtime.ClientBlock) > 0 {
			clientAllow, clientBlock = current.Runtime.ClientAllow, current.Runtime.ClientBlock
		}
		p2pThreshold := firewall.DefaultP2PUDPThreshold
		if current.Runtime.P2PUDPThreshold != nil {
			p2pThreshold = *current.Runtime.P2PUDPThreshold
		}
		policy := firewall.Config{IPv6RouteTable: *ipv6RouteTable, ClientIncludeIPv4: *clientIncludeIPv4, ClientExcludeIPv4: *clientExcludeIPv4, ClientIncludeIPv6: *clientIncludeIPv6, ClientExcludeIPv6: *clientExcludeIPv6, CommonPorts: firewall.CommonPortsFor(current.Runtime.CommonPortsOnly), FakeIPCIDR4: current.Runtime.FakeIPCIDR4, FakeIPCIDR6: current.Runtime.FakeIPCIDR6, P2PUDPThreshold: p2pThreshold}
		if parsedPolicy, policyErr := firewall.ParseClientPolicy(clientAllow, clientBlock); policyErr == nil {
			policy.ApplyClientPolicy(parsedPolicy)
			logger.Info("client_policy_applied", map[string]string{
				"allow": fmt.Sprintf("%d", len(clientAllow)),
				"block": fmt.Sprintf("%d", len(clientBlock)),
			})
		} else {
			// 坏条目不能静默生效：报出来并保持无名单（全代理减黑名单）。
			logger.Info("client_policy_invalid", map[string]string{"error": policyErr.Error()})
		}
		// 最低版本可能来自上面的 OSS 配置；这里只计算「实际上报版本」用于日志，
		// 不回写构建版本 —— UI 与更新判定都要看到真实版本。
		logger.Info("client_version_effective", map[string]string{
			"version":          version,
			"reported_version": v2board.EffectiveVersion(version, current.Site.MinimumVersion),
			"minimum_version":  current.Site.MinimumVersion,
			"user_agents":      fmt.Sprintf("%d", len(current.Site.UserAgents)),
		})
		if err := serveCoreProcess(store, logger, *coreBinary, *coreDataDir, *coreSocket, *outboundMode, *certificateDir, *dataDir, *releasePrefix, transparent, *firewallScript, lanInterfaces, *routeTable, policy, *webUI, *webPort, *webListenAddress, *controllerPort, *mixedPort); err != nil {
			fatal(err)
		}
		return
	}
	if !*applyStdin {
		logger.Info("initialized", map[string]string{"device_id": current.DeviceID})
		return
	}
	if *coreSocket == "" {
		fatal(fmt.Errorf("--core-socket is required with --apply-stdin"))
	}
	config, err := io.ReadAll(os.Stdin)
	if err != nil {
		fatal(fmt.Errorf("read configuration: %w", err))
	}
	if len(config) == 0 {
		fatal(fmt.Errorf("configuration is empty"))
	}
	secret, err := store.LoadSecret()
	if err != nil {
		fatal(err)
	}
	if err := coreclient.Apply(*coreSocket, secret, config); err != nil {
		fatal(err)
	}
	logger.Info("configuration_applied", nil)
}

// appendFlagEntries merges comma-separated flag values into a device entry list,
// used as the fallback when the saved device policy is empty.
func appendFlagEntries(target []string, values ...string) []string {
	for _, value := range values {
		for _, entry := range strings.Split(value, ",") {
			if entry = strings.TrimSpace(entry); entry != "" {
				target = append(target, entry)
			}
		}
	}
	return target
}

func serveCoreProcess(store *state.Store, logger *safelog.Logger, coreBinary, coreDataDir, coreSocket, outboundMode, certificateDir, updateStateDir, releasePrefix string, transparent configbuilder.Options, firewallScript, lanInterface string, routeTable uint, policy firewall.Config, webUI bool, webPort uint, webListenAddress string, controllerPort, mixedPort uint) error {
	if coreBinary == "" || coreDataDir == "" || coreSocket == "" {
		return fmt.Errorf("--core-binary, --core-data-dir, and --core-socket are required with --serve-core")
	}
	if controllerPort == 0 || controllerPort > 65535 {
		return fmt.Errorf("--controller-port must be 1-65535")
	}
	validatedSocket, err := pathguard.ValidateSocket(coreSocket)
	if err != nil {
		return fmt.Errorf("invalid --core-socket: %w", err)
	}
	coreSocket = validatedSocket
	controllerSecret, err := store.LoadControllerSecret()
	if err != nil {
		return err
	}
	privateController := &controller.Client{
		Address: fmt.Sprintf("127.0.0.1:%d", controllerPort),
		Secret:  controllerSecret,
	}
	appCurrent, err := store.LoadOrInit()
	if err != nil {
		return err
	}
	appClient := &v2board.Client{Version: version, HTTPClient: panelHTTP}
	appClient.SetMinimumVersion(appCurrent.Site.MinimumVersion)
	appManager, err := manager.New(store, appClient, manager.RuntimeOptions{
		CoreSocket:     coreSocket,
		CoreDataDir:    coreDataDir,
		CertificateDir: certificateDir,
		Transparent:    transparent,
		Controller:     privateController,
		MixedPort:      uint16(mixedPort),
	})
	if err != nil {
		return err
	}
	// 应用持久化的内存调优（用户可在网页修改）：web 进程可运行时调整，
	// core 进程通过子进程环境变量传入（空 = 内置默认）。
	memTuning := appManager.MemoryTuning()
	applyWebMemoryLimit(memTuning.WebMemLimitMB, memTuning.WebGOGC)
	coreMemoryLimit := ""
	if memTuning.CoreMemLimitMB > 0 {
		coreMemoryLimit = fmt.Sprintf("%dMiB", memTuning.CoreMemLimitMB)
	}
	coreGOGC := ""
	if memTuning.CoreGOGC > 0 {
		coreGOGC = fmt.Sprintf("%d", memTuning.CoreGOGC)
	}
	process, err := lifecycle.Start(lifecycle.CoreOptions{
		Binary:       coreBinary,
		DataDir:      coreDataDir,
		SocketPath:   coreSocket,
		SecretPath:   store.SecretPath(),
		Output:       os.Stderr,
		MemoryLimit:  coreMemoryLimit,
		GOGC:         coreGOGC,
		MemCeilingMB: memTuning.CoreMemLimitMB,
	})
	if err != nil {
		return err
	}
	defer func() { _ = process.Stop() }()

	var network *firewall.Controller
	// tun 模式由内核 TUN 自己接管路由与 DNS（dns-hijack），不需要防火墙
	// 脚本；tproxy / redirect 模式都通过脚本建规则。
	if transparent.DNSPort != 0 && transparent.TransparentMode != configbuilder.TransparentTun {
		if firewallScript == "" || lanInterface == "" {
			return fmt.Errorf("--firewall-script and --lan-interface are required with --enable-tproxy")
		}
		network, err = firewall.New(firewall.Config{
			Script:            firewallScript,
			LANInterface:      lanInterface,
			Mode:              transparent.TransparentMode,
			RedirPort:         transparent.RedirPort,
			TProxyPort:        transparent.TProxyPort,
			DNSPort:           transparent.DNSPort,
			TProxyMark:        transparent.TProxyMark,
			RouteTable:        routeTable,
			EnableIPv6:        transparent.EnableIPv6,
			IPv6RouteTable:    policy.IPv6RouteTable,
			ClientIncludeIPv4: policy.ClientIncludeIPv4,
			ClientExcludeIPv4: policy.ClientExcludeIPv4,
			ClientIncludeIPv6: policy.ClientIncludeIPv6,
			ClientExcludeIPv6: policy.ClientExcludeIPv6,
			CommonPorts:       policy.CommonPorts,
			FakeIPCIDR4:       policy.FakeIPCIDR4,
			FakeIPCIDR6:       policy.FakeIPCIDR6,
			ClientIncludeMAC:  policy.ClientIncludeMAC,
			ClientExcludeMAC:  policy.ClientExcludeMAC,
			P2PUDPThreshold:   policy.P2PUDPThreshold,
		})
		if err != nil {
			return err
		}
	}
	control := orchestrator.New(appManager, network)
	// 单设备 UDP 并发异常时把它的 UDP 旁路掉（判定在用户态，见 p2pguard.go）。
	control.StartP2PGuard()
	devLock, err := devmode.Open(store.Dir())
	if err != nil {
		return err
	}
	control.SetDevMode(devLock)
	defer func() {
		if err := control.Close(); err != nil {
			logger.Info("firewall_cleanup_failed", map[string]string{"error": err.Error()})
		}
	}()
	// reapplyAfterCoreRestart runs after every (re)start of the core so the
	// dashboard has proxy groups/nodes. It does NOT toggle interception
	// itself: setIntercept controls whether the firewall is attached, so the
	// graceful-restart flow can keep LAN direct during the swap window and
	// re-take-over afterwards (see restartCore).
	reapplyAfterCoreRestart := func(ctx context.Context, setIntercept bool) error {
		if !waitForCoreSocket(coreSocket, 15*time.Second) {
			// 等待超时不直接失败：ApplySaved 自己会报连接错误，但这里留一条日志，
			// 排查时能区分「内核没起来」和「起来但配置被拒」。
			logger.Info("core_socket_wait_timeout", map[string]string{"socket": coreSocket})
		}
		if appManager.Snapshot().LoggedIn {
			if err := control.ApplySaved(ctx, outboundMode); err != nil {
				logger.Info("restart_apply_degraded", map[string]string{"error": err.Error()})
				// 只做运行时 detach（不持久化）：保存的开关状态保留，
				// 下次启动/用户点开关即可恢复，避免重启后代理永久变关。
				_ = control.SetProxyEnabledRuntime(ctx, false)
				return err
			}
			logger.Info("restart_config_applied", map[string]string{"outbound_mode": outboundMode})
			if setIntercept && appManager.Snapshot().ProxyEnabled {
				return control.SetProxyEnabled(ctx, true)
			}
			return nil
		}
		if err := appManager.ApplyInert(ctx); err != nil {
			logger.Info("restart_inert_failed", map[string]string{"error": err.Error()})
			return err
		}
		logger.Info("restart_apply_inert", nil)
		return nil
	}
	// RestartCore stops the current core and starts a fresh one, then
	// re-applies the subscription so memory tuning takes effect immediately.
	//
	// Ordering is critical: the OLD core must stop first so its TCP ports
	// (mixed 7890 / tproxy 7893 / dns 7874) and config socket are released;
	// otherwise the new core fails to bind and exits before the socket is
	// ready, leaving the supervisor watching a dead process.
	//
	// Connectivity fallback: before the old core stops, interception is
	// detached (firewall stop clears DNS redirect + TProxy rules) so LAN
	// traffic falls back to direct/upstream DNS — domestic access is NOT
	// interrupted during the restart window. Once the new core is up and the
	// saved config is applied, SetProxyEnabled(true) re-attaches interception
	// and the router takes over again automatically.
	var processMu sync.Mutex
	// restartMu serializes the WHOLE restart sequence (detach → stop → start →
	// reapply → re-attach). processMu only guards the process pointer and the
	// restart-window flag; without end-to-end serialization two overlapping
	// restarts (web button double-fire, restart racing a config apply) could
	// stop a freshly started core and leave `process` pointing at one that
	// already exited — the supervisor would then treat the next Done as fatal
	// ("core exited unexpectedly") and tear down a healthy installation.
	var restartMu sync.Mutex
	coreRestarting := false
	restartCore := func(ctx context.Context) error {
		restartMu.Lock()
		defer restartMu.Unlock()
		memTuning := appManager.MemoryTuning()
		coreMemLimit := ""
		if memTuning.CoreMemLimitMB > 0 {
			coreMemLimit = fmt.Sprintf("%dMiB", memTuning.CoreMemLimitMB)
		}
		coreGOGC := ""
		if memTuning.CoreGOGC > 0 {
			coreGOGC = fmt.Sprintf("%d", memTuning.CoreGOGC)
		}
		processMu.Lock()
		old := process
		processMu.Unlock()
		// 1) Detach interception first so LAN keeps working (direct + upstream
		// DNS) while the core restarts. Best-effort: keep state consistent.
		wasEnabled := appManager.Snapshot().ProxyEnabled
		if wasEnabled {
			logger.Info("restart_fallback_direct", nil)
			// 运行时 detach（不持久化）：崩溃/失败也不会丢掉开关状态
			if err := control.SetProxyEnabledRuntime(ctx, false); err != nil {
				logger.Info("restart_fallback_detach_warn", map[string]string{"error": err.Error()})
			}
		}
		// The geo database files are fetched lazily by the core on start and
		// never refreshed when the geox-url changes. Before launching a new
		// core, drop the locally cached geo files so it downloads the files
		// matching the currently selected mode (lite default).
		clearGeoCache(coreDataDir, appManager.GeoMode())
		// 2) Mark the restart window, stop the old core (frees ports/socket),
		// then start the new one. While coreRestarting is true the supervisor
		// treats every stale Done as transient and keeps waiting — it only
		// exits when the CURRENT generation's process ends (see loop below).
		processMu.Lock()
		coreRestarting = true
		processMu.Unlock()
		if err := old.Stop(); err != nil {
			processMu.Lock()
			coreRestarting = false
			processMu.Unlock()
			return fmt.Errorf("restart core stop: %w", err)
		}
		// 3) Start the new core.
		next, err := lifecycle.Start(lifecycle.CoreOptions{
			Binary:       coreBinary,
			DataDir:      coreDataDir,
			SocketPath:   coreSocket,
			SecretPath:   store.SecretPath(),
			Output:       os.Stderr,
			MemoryLimit:  coreMemLimit,
			GOGC:         coreGOGC,
			MemCeilingMB: memTuning.CoreMemLimitMB,
		})
		if err != nil {
			processMu.Lock()
			coreRestarting = false
			processMu.Unlock()
			return err
		}
		processMu.Lock()
		process = next
		coreRestarting = false
		processMu.Unlock()
		if err := reapplyAfterCoreRestart(ctx, false); err != nil {
			return err
		}
		// 4) Re-attach interception if it was on before the restart so the
		// router takes over again automatically.
		if wasEnabled {
			logger.Info("restart_takeover", nil)
			if err := control.SetProxyEnabled(ctx, true); err != nil {
				logger.Info("restart_takeover_warn", map[string]string{"error": err.Error()})
				return fmt.Errorf("restart reapply interception: %w", err)
			}
		}
		logger.Info("core_restarted", nil)
		return nil
	}
	control.SetCoreRestarter(restartCore)
	// Always re-apply the saved subscription after a restart when the account is
	// still logged in, even if interception was left off: the core must be
	// populated with proxy groups/nodes so the dashboard works and the proxy
	// switch can take effect immediately afterwards. Startup passes
	// setIntercept=true so the normal boot path (already-on switch) attaches
	// the firewall exactly once.
	if err := reapplyAfterCoreRestart(context.Background(), true); err != nil {
		logger.Info("startup_apply_warn", map[string]string{"error": err.Error()})
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	collector := telemetry.New(privateController)
	collector.Start(ctx)
	control.AttachTelemetry(collector)

	// 设备自测：面板按钮（经 web 层）和无人值守触发文件
	// （<data-dir>/selftest/lf-selftest.json，由安装脚本/CI 写入）两条入口共用同一个
	// 执行器，状态/结果/日志都落在这个子目录里，不污染 state/secret 等根级文件。
	// 脚本取当前发布目录，升级切换发布后新进程自然用新脚本。
	selfTest := selftest.NewRunner(filepath.Join(updateStateDir, "selftest"),
		filepath.Join(releasePrefix, "current", "scripts", "smoke-router.sh"))
	go selfTest.Watch(ctx)

	var webServer *web.Server
	if webUI {
		if webPort == 0 || webPort > 65535 {
			return fmt.Errorf("--web-port must be 1-65535")
		}
		lanIP := webListenAddress
		if lanIP == "" {
			var err error
			lanIP, err = lanaddr.OpenWrtLANIPv4(context.Background())
			if err != nil {
				return err
			}
		} else if _, err := lanaddr.AddressAllowLoopback(lanIP, uint16(webPort)); err != nil {
			return err
		}
		webServer, err = web.Start(web.Options{ListenAddress: lanIP, Port: uint16(webPort), Backend: control,
			// 一键更新：面板下发安装脚本，进度落盘在 updateStateDir，安装脚本重启本
			// 服务后前端仍能读到最终结果。
			SelfTest: selfTest,
			// 浏览器会话落在受保护的数据目录里：服务更新/重启后同一浏览器仍保持登录。
			SessionFile: filepath.Join(updateStateDir, "web-sessions.json"),
			Updater:     newUpdateRunner(releasePrefix, updateStateDir)})
		if err != nil {
			return err
		}
		defer func() { _ = webServer.Close(context.Background()) }()
		logger.Info("web_started", map[string]string{"address": webServer.Address()})
	}

	logger.Info("core_started", nil)
	// conntrack 自愈守护：上游网关/光猫重启时，失效连接会疯狂重试并冲爆内核
	// 连接跟踪表（表满后新连接全部被丢弃 -> 局域网断网、节点测速全失败，
	// 且旧条目要等 established 超时才回收，不会自愈）。这里不依赖防火墙
	// 脚本，直接监控并自动扩容/清表。
	netsafe.Start(ctx, netsafe.Options{
		Report: func(msg string) {
			logger.Info("netsafe_conntrack", map[string]string{"action": msg})
		},
	})
	// 时钟校准：设备时间不对时 LFExp Hello 会落在服务端 30 秒窗口外。
	// 只把偏移下发给内核，不改系统时钟；失败静默（不阻塞启动）。
	go appManager.RefreshClockOffset(ctx)
	autorefresh.Start(ctx, control, 24*time.Hour, func(err error) {
		if err != nil {
			logger.Info("daily_subscription_refresh_failed", map[string]string{"error": err.Error()})
			return
		}
		logger.Info("daily_subscription_refreshed", nil)
	})

	// 诊断上报：定时 10 分钟 + 失败现场触发；开关不在租约内时 Start 内部直接跳过。
	diag.Start(ctx, 10*time.Minute, func(c context.Context) error {
		return appManager.ReportDiagnostics(c, diagHeader(version), diag.DefaultCollector().Snapshot())
	})
	for {
		processMu.Lock()
		current := process
		processMu.Unlock()
		select {
		case <-current.Done():
			// A restart may have stopped the old process and started a new
			// one; the flag/generation are read FRESH under the lock at
			// wake-up time (never from a pre-select snapshot) so a Done that
			// races the restart window is always treated as transient.
			processMu.Lock()
			stale := coreRestarting || process != current

			processMu.Unlock()
			if stale {
				continue
			}
			if err := current.Err(); err != nil {
				return fmt.Errorf("core exited unexpectedly: %w", err)
			}
			return nil
		case <-ctx.Done():
			processMu.Lock()
			c := process
			processMu.Unlock()
			if err := c.Stop(); err != nil {
				logger.Info("core_stopped", map[string]string{"error": err.Error()})
			}
			return nil
		}
	}
}

// toUserAgentPresets converts remote-config user agent presets to persisted
// state values (first non-empty entry wins per label).
func toUserAgentPresets(in []brand.UserAgentConfig) []state.UserAgentPreset {
	out := make([]state.UserAgentPreset, 0, len(in))
	for _, item := range in {
		out = append(out, state.UserAgentPreset{Label: item.Label, Value: item.Value})
	}
	return out
}

// clearGeoCache removes the locally cached geo database files so the next core
// start downloads the set matching the selected mode (lite by default). The
// core looks these up in its data dir and the mihomo home (often
// /root/.config/mihomo or /.config/mihomo depending on the process HOME, plus
// the -d data dir); removing every candidate is harmless when absent.
func clearGeoCache(coreDataDir, _ string) {
	dirs := append([]string{coreDataDir}, homeConfigMihomoDirs()...)
	names := []string{"geoip.metadb", "GeoIP.dat", "Country.mmdb", "geoip.dat",
		"GeoSite.dat", "geosite.dat", "ASN.mmdb", "GeoLite2-ASN.mmdb"}
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		for _, name := range names {
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); err == nil {
				_ = os.Remove(path)
			}
		}
	}
}

// homeConfigMihomoDirs returns the candidate mihomo home config directories:
// $HOME/.config/mihomo first, then /.config/mihomo (when the daemon runs with
// an empty HOME).
func homeConfigMihomoDirs() []string {
	var candidates []string
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, ".config", "mihomo"))
	}
	candidates = append(candidates, filepath.Join(string(filepath.Separator), ".config", "mihomo"))
	return candidates
}

func loginAndRefresh(store *state.Store, current *state.RouterState, logger *safelog.Logger, remoteURLs []string, configKey, email string) error {
	// 获取远程加密配置
	var site state.SiteState
	if len(remoteURLs) > 0 {
		logger.Info("remote_config_fetch_start", map[string]string{"urls": fmt.Sprintf("%d", len(remoteURLs))})
		brandCfg := &brand.Config{
			RemoteConfigURLs: remoteURLs,
			ConfigKey:        configKey,
		}
		remoteConfig, err := brand.FetchRemoteConfig(context.Background(), brandCfg, bootstrapFor)
		if err != nil {
			return fmt.Errorf("fetch remote config: %w", err)
		}
		logger.Info("remote_config_fetched", map[string]string{
			"domains":        fmt.Sprintf("%d", len(remoteConfig.Domain)),
			"public_domains": fmt.Sprintf("%d", len(remoteConfig.PublicDomains)),
		})

		// 构建站点配置
		site = state.SiteState{
			APISites:       remoteConfig.Domain,
			SiteName:       remoteConfig.SiteName["en"],
			SiteNameZh:     remoteConfig.SiteName["zh"],
			Logo:           remoteConfig.Logo,
			MinimumVersion: remoteConfig.MinimumVersion,
			UserAgents:     toUserAgentPresets(remoteConfig.UserAgents),
		}
		if site.SiteName == "" {
			site.SiteName = remoteConfig.SiteName["zh"]
		}
	} else {
		return fmt.Errorf("--brand-config is required with --login-email")
	}

	passwordBytes, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("read panel password: %w", err)
	}
	password := strings.TrimRight(string(passwordBytes), "\r\n")
	if password == "" {
		return fmt.Errorf("panel password is empty")
	}

	client := &v2board.Client{Version: version, HTTPClient: panelHTTP}
	client.SetMinimumVersion(site.MinimumVersion)
	ctx := context.Background()
	dev := v2board.Device{ID: current.DeviceID, Info: device.Local()}
	auth, apiBase, _, err := client.Login(ctx, site, dev, strings.TrimSpace(email), password, nil)
	password = ""
	if err != nil {
		return err
	}
	descriptor, err := client.GetSubscribe(ctx, apiBase, site, auth, dev)
	if err != nil {
		return err
	}
	download, err := client.DownloadSubscription(ctx, descriptor, site, dev)
	if err != nil {
		return err
	}
	current.Site = site
	current.Site.UserAgent = client.UserAgent(site)
	current.Auth = auth
	current.Auth.SubscriptionKey = descriptor.Key
	current.Subscription = download.State
	if err := store.Save(current); err != nil {
		return err
	}
	// 只记密文长度：完整 ciphertext 每次数十 KB 且无独立价值（state.enc 里就有），
	// 落进 journald 只会膨胀日志。
	logger.Info("subscription_refreshed", map[string]string{
		"email":             email,
		"subscription_size": fmt.Sprintf("%d", len(download.State.Ciphertext)),
	})
	return nil
}

// waitForCoreSocket polls the core configuration socket until it accepts
// connections or the timeout elapses. Returns true when ready.
func waitForCoreSocket(path string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("unix", path, 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

func applySavedSubscription(store *state.Store, current *state.RouterState, logger *safelog.Logger, coreSocket, outboundMode, certificateDir string, transparent configbuilder.Options, controllerPort uint) error {
	if coreSocket == "" {
		return fmt.Errorf("--core-socket is required with --apply-saved")
	}
	if controllerPort == 0 || controllerPort > 65535 {
		return fmt.Errorf("--controller-port must be 1-65535")
	}
	if strings.TrimSpace(outboundMode) != "" {
		current.Runtime.OutboundMode = strings.ToLower(strings.TrimSpace(outboundMode))
		if err := store.Save(current); err != nil {
			return err
		}
	}
	plain, err := v2board.DecryptSavedSubscription(current.Subscription, current.Auth)
	if err != nil {
		return err
	}
	defer zero(plain)
	controllerSecret, err := store.LoadControllerSecret()
	if err != nil {
		return err
	}
	config, err := configbuilder.Build(plain, configbuilder.Options{
		DeviceID:       current.DeviceID,
		DeviceName:     device.Local().Name,
		OutboundMode:   current.Runtime.OutboundMode,
		CertificateDir: certificateDir,
		// 透明代理方式必须与启动时一致：tun/redirect 模式下 TProxyPort 为 0，
		// 若这里退回旧的 tproxy 推断，Web UI 保存订阅会构建失败。
		TransparentMode:  transparent.TransparentMode,
		TunStack:         transparent.TunStack,
		TunDevice:        transparent.TunDevice,
		RedirPort:        transparent.RedirPort,
		TProxyPort:       transparent.TProxyPort,
		DNSPort:          transparent.DNSPort,
		TProxyMark:       transparent.TProxyMark,
		CoreRoutingMark:  transparent.CoreRoutingMark,
		FakeIPDNS:        transparent.FakeIPDNS,
		EnableIPv6:       transparent.EnableIPv6,
		MixedPort:        transparent.MixedPort,
		TCPConcurrent:    transparent.TCPConcurrent,
		BlockDoH:         transparent.BlockDoH,
		BlockQUIC:        transparent.BlockQUIC,
		ControllerAddr:   fmt.Sprintf("127.0.0.1:%d", controllerPort),
		ControllerSecret: controllerSecret,
	})
	if err != nil {
		return err
	}
	defer zero(config)
	secret, err := store.LoadSecret()
	if err != nil {
		return err
	}
	if err := coreclient.Apply(coreSocket, secret, config); err != nil {
		return err
	}
	logger.Info("saved_subscription_applied", map[string]string{"outbound_mode": current.Runtime.OutboundMode})
	return nil
}

func transparentOptions(enabled bool, tproxyPort, dnsPort, mixedPort, tproxyMark, coreRoutingMark uint, enableIPv6 bool, blockDoH, blockQUIC bool) (configbuilder.Options, error) {
	// BlockDoH / BlockQUIC 与透明代理是否启用无关：它们只影响内核规则
	// （阻断 DoH 域名与 QUIC 以强制客户端走内核 DNS / TCP），未启用透明代理时
	// 同样可以生效。
	opts := configbuilder.Options{MixedPort: uint16(mixedPort), BlockDoH: blockDoH, BlockQUIC: blockQUIC}
	if !enabled {
		return opts, nil
	}
	// 拦截方式由 runtime.env 的 TRANSPARENT_MODE 决定（start.sh 会按本机内核
	// 能力探测后再 export；未设置时退回 tproxy，与旧配置完全兼容）：
	//   tproxy   mangle TPROXY（需要 xt_TPROXY / nft tproxy；TCP+UDP 全覆盖）
	//   tun      内核 TUN（只需 /dev/net/tun；TCP+UDP 全覆盖）
	//   redirect nat REDIRECT（只需 xt_REDIRECT；只覆盖 TCP + DNS）
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("TRANSPARENT_MODE")))
	if mode == "" {
		mode = configbuilder.TransparentTProxy
	}
	common := func(o configbuilder.Options) configbuilder.Options {
		// Local HTTP/SOCKS port used by the dashboard network-detection card
		// so the probe follows the proxy exit when interception is active.
		o.MixedPort = uint16(mixedPort)
		o.TCPConcurrent = true
		o.UnifiedDelay = true
		o.BlockDoH = blockDoH
		o.BlockQUIC = blockQUIC
		o.EnableIPv6 = enableIPv6
		o.FakeIPDNS = true
		return o
	}
	switch mode {
	case configbuilder.TransparentTun:
		if dnsPort == 0 || dnsPort > 65535 {
			return configbuilder.Options{}, fmt.Errorf("invalid DNS port for tun mode")
		}
		o := common(opts)
		o.TransparentMode = configbuilder.TransparentTun
		o.DNSPort = uint16(dnsPort)
		o.TunStack = strings.TrimSpace(os.Getenv("TUN_STACK"))
		o.TunDevice = strings.TrimSpace(os.Getenv("TUN_DEVICE"))
		return o, nil
	case configbuilder.TransparentRedirect:
		if dnsPort == 0 || dnsPort > 65535 {
			return configbuilder.Options{}, fmt.Errorf("invalid DNS port for redirect mode")
		}
		redirPort := 0
		if raw := strings.TrimSpace(os.Getenv("REDIR_PORT")); raw != "" {
			parsed, parseErr := strconv.Atoi(raw)
			if parseErr != nil || parsed <= 0 || parsed > 65535 {
				return configbuilder.Options{}, fmt.Errorf("invalid REDIR_PORT %q", raw)
			}
			redirPort = parsed
		}
		if redirPort == 0 {
			redirPort = 7892
		}
		o := common(opts)
		o.TransparentMode = configbuilder.TransparentRedirect
		o.RedirPort = uint16(redirPort)
		o.DNSPort = uint16(dnsPort)
		return o, nil
	case configbuilder.TransparentTProxy:
		if tproxyPort == 0 || tproxyPort > 65535 || dnsPort == 0 || dnsPort > 65535 || tproxyMark == 0 || tproxyMark > 0xffffffff || coreRoutingMark == 0 || coreRoutingMark > 0xffffffff || tproxyMark == coreRoutingMark {
			return configbuilder.Options{}, fmt.Errorf("invalid TProxy port or marks")
		}
		o := common(opts)
		o.TransparentMode = configbuilder.TransparentTProxy
		o.TProxyPort = uint16(tproxyPort)
		o.DNSPort = uint16(dnsPort)
		o.TProxyMark = uint32(tproxyMark)
		o.CoreRoutingMark = uint32(coreRoutingMark)
		return o, nil
	default:
		return configbuilder.Options{}, fmt.Errorf("invalid TRANSPARENT_MODE %q (expect tproxy|tun|redirect)", mode)
	}
}

// envBoolDefault 读取布尔型环境变量（用于 runtime.env 里的开关）。
// 未设置或取值无法识别时返回 def；1/true/yes/on 为真，0/false/no/off 为假。
func envBoolDefault(key string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func installUpdate(prefix, manifestURL string) error {
	if manifestURL == "" {
		return fmt.Errorf("--update-manifest is required")
	}
	release, err := updater.Fetch(context.Background(), manifestURL, releaseHTTP)
	if err != nil {
		return err
	}
	if _, err := updater.Stage(context.Background(), release, prefix, releaseHTTP); err != nil {
		return err
	}
	return updater.Activate(prefix, release.Manifest.Version, func(path string) error {
		candidate := filepath.Join(path, "bin", "lfrouterd")
		command := exec.Command(candidate, "--self-check")
		if output, err := command.CombinedOutput(); err != nil || len(output) != 0 {
			return fmt.Errorf("candidate self-check failed: %w", err)
		}
		return nil
	})
}

func runSelfCheck() error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("self-check: resolve executable: %w", err)
	}
	core := filepath.Join(filepath.Dir(executable), "mihomo-lfexp")
	info, err := os.Stat(core)
	if err != nil {
		return fmt.Errorf("self-check: missing sibling Mihomo core: %w", err)
	}
	if info.Mode()&0o111 == 0 {
		return fmt.Errorf("self-check: sibling Mihomo core is not executable")
	}
	command := exec.Command(core, "-v")
	if output, err := command.CombinedOutput(); err != nil || len(output) == 0 {
		return fmt.Errorf("self-check: Mihomo version probe failed: %w", err)
	}
	return nil
}

func zero(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "lfrouterd:", err)
	os.Exit(1)
}
