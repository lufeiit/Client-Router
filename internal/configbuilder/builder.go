// Package configbuilder builds the final Mihomo YAML entirely in memory from
// an already-decrypted v2board subscription and local router preferences.
package configbuilder

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	ModeSimple = "simple"
	ModeSplit  = "split"
	ModeGlobal = "global"
)

var (
	ErrInvalidSubscription = errors.New("configbuilder: invalid subscription document")
	ErrInvalidMode         = errors.New("configbuilder: invalid outbound mode")
)

// Options controls the local-only transformations applied to an encrypted
// panel subscription before the final YAML is delivered to Mihomo.
// 透明代理拦截方式（Options.TransparentMode）。三者对内核的要求不同：
//
//	tproxy   - mangle 表 TPROXY target（xt_TPROXY 或 nft tproxy），TCP/UDP
//	           全覆盖、性能最好；部分官方固件内核未编译该 target。
//	tun      - 内核 TUN 设备（/dev/net/tun），由内核自己接管路由，对内核
//	           模块要求最低，TCP/UDP 全覆盖。
//	redirect - nat 表 REDIRECT target（xt_REDIRECT），只覆盖 TCP 与 DNS
//	           （其他 UDP 不转发），是老设备/官方固件最稳的回落。
const (
	TransparentTProxy   = "tproxy"
	TransparentTun      = "tun"
	TransparentRedirect = "redirect"
)

type Options struct {
	DeviceID         string
	DeviceName       string
	OutboundMode     string
	CertificateDir   string
	TProxyPort       uint16
	DNSPort          uint16
	TProxyMark       uint32
	CoreRoutingMark  uint32
	FakeIPDNS        bool
	EnableIPv6       bool
	ControllerAddr   string
	ControllerSecret string
	// MixedPort exposes a local HTTP/SOCKS proxy for outbound IP detection
	// (network detection card) without adding WAN firewall rules.
	MixedPort uint16
	// TCPConcurrent enables mihomo's tcp-concurrent optimization for lower
	// proxy latency (matches FlClash delay testing behaviour).
	TCPConcurrent bool
	// UnifiedDelay enables mihomo's unified-delay (removes handshake overhead
	// from measured latency, matches FlClash delay testing behaviour).
	UnifiedDelay bool
	// GeoURLs are optional overrides for the mihomo geo databases. When
	// non-empty (full map), they replace the built-in geox-url (ShellCrash
	// style compact geoip/geosite selection from the web UI).
	GeoURLs map[string]string
	// BlockDoH 阻断客户端的加密 DNS（DoH，走 443/HTTPS），迫使其回落到
	// 内核 fake-ip 解析。只匹配 DoH 域名，**不涉及 DoT(853)**，也不封任何
	// IP 地址；全局模式（global）下 rules 不参与匹配，本项自然不生效。
	BlockDoH bool
	// BlockQUIC 阻断 QUIC（UDP 443 / HTTP3），迫使客户端回落到 TCP/TLS。
	// 只匹配 UDP + 443：DoT(853)/DoQ 不涉及，TCP 443 与任何 IP 都不受影响。
	// lfexp 隧道本身即 TCP，内网 UDP 从不以 UDP 形式出现在链路层，
	// 因此本项不改变链路层特征，只改变隧道内的封装形式。
	BlockQUIC bool
	// TransparentMode 选择拦截方式（TransparentTProxy / TransparentTun /
	// TransparentRedirect）。空串时按旧行为（FakeIPDNS / TProxyPort /
	// DNSPort 任一非零即 tproxy），保证既有调用方与测试不变。
	TransparentMode string
	// TunStack：system（默认，性能好）| gvisor（小内存友好）| mixed。
	TunStack string
	// TunDevice：可选的 TUN 设备名（留空由内核自选）。
	TunDevice string
	// RedirPort：redirect 模式下 nat REDIRECT 的目标端口（mihomo redir-port）。
	RedirPort uint16
	// LocalHosts 是「域名 → 地址」覆盖表，写进内核顶层 hosts：内核 DNS 先查它
	// 再走 fake-ip/上游解析。防火墙把 LAN 的 udp/tcp 53 重定向到内核 DNS，所以
	// 局域网设备即使配的是公共 DNS 也会拿到这里的本地地址（DoH/DoT 除外）。
	LocalHosts map[string]string
}

// Build injects LFExp device metadata, selects the panel-provided simple or
// split configuration set, removes all LFExp control fields, and serializes a
// standard Mihomo configuration. The result must not be written to disk.
// configureLocalHosts 把面板里配置的「域名 → 局域网 IP」并入内核顶层 hosts。
// 内核 DNS 对 hosts 的优先级高于 fake-ip 与上游解析（命中时直接返回真实地址，
// 不会分配 fake-ip）；而 LAN 的 udp/tcp 53 已被防火墙重定向到内核 DNS，所以
// 客户端即使使用公共 DNS 也会拿到这里的本地地址。DoH/DoT 不受影响（DoH 可用
// 现有的「阻断 DoH」开关兜底）。订阅里自带的 hosts 条目会保留，同名时以用户
// 配置为准。
func configureLocalHosts(config map[string]any, options Options) {
	if len(options.LocalHosts) == 0 {
		return
	}
	existing, _ := config["hosts"].(map[string]any)
	if existing == nil {
		existing = map[string]any{}
	}
	for domain, addr := range options.LocalHosts {
		existing[domain] = addr
	}
	config["hosts"] = existing
}

func Build(subscription []byte, options Options) ([]byte, error) {
	if strings.TrimSpace(options.DeviceID) == "" || strings.TrimSpace(options.DeviceName) == "" {
		return nil, errors.New("configbuilder: device ID and name are required")
	}
	var config map[string]any
	if err := yaml.Unmarshal(subscription, &config); err != nil || config == nil {
		return nil, ErrInvalidSubscription
	}
	if err := injectLFExpDevices(config, options); err != nil {
		return nil, err
	}
	if err := selectOutboundMode(config, options.OutboundMode); err != nil {
		return nil, err
	}
	// DoH / QUIC 阻断必须放在 selectOutboundMode 之后：rules 在该函数内才被写入。
	if err := configureDoHBlock(config, options); err != nil {
		return nil, err
	}
	if err := configureQUICBlock(config, options); err != nil {
		return nil, err
	}
	if err := configureLatency(config, options); err != nil {
		return nil, err
	}
	if err := configureTransparentProxy(config, options); err != nil {
		return nil, err
	}
	if err := configureController(config, options); err != nil {
		return nil, err
	}
	if err := configureGeoURLs(config, options); err != nil {
		return nil, err
	}
	configureLocalHosts(config, options)
	for key := range config {
		if strings.HasPrefix(key, "lfexp-") {
			delete(config, key)
		}
	}
	result, err := yaml.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("configbuilder: encode final configuration: %w", err)
	}
	return result, nil
}

func configureController(config map[string]any, options Options) error {
	if options.ControllerAddr == "" && options.ControllerSecret == "" {
		return nil
	}
	if options.ControllerAddr == "" || options.ControllerSecret == "" {
		return errors.New("configbuilder: controller address and secret must be configured together")
	}
	config["external-controller"] = options.ControllerAddr
	config["secret"] = options.ControllerSecret
	return nil
}

// configureGeoURLs injects user-selected geo database download URLs so the
// core fetches a compact/lite set on small-storage devices (ShellCrash
// style). Keys are mihomo geox-url fields: geoip, mmdb, geosite, asn.
func configureGeoURLs(config map[string]any, options Options) error {
	if len(options.GeoURLs) == 0 {
		return nil
	}
	// Keep any prior overrides from the subscription (rare), then merge.
	geox := map[string]any{}
	if existing, ok := config["geox-url"].(map[string]any); ok {
		for k, v := range existing {
			geox[k] = v
		}
	}
	for key, value := range options.GeoURLs {
		if value != "" {
			geox[key] = value
		}
	}
	config["geox-url"] = geox
	return nil
}

// GroupNames returns the policy-group names in their shipped order from a
// built config so the web UI can mirror the panel subscription ordering
// (mihomo's /proxies response is an unordered map).
func GroupNames(config []byte) []string {
	var doc map[string]any
	if err := yaml.Unmarshal(config, &doc); err != nil {
		return nil
	}
	raw, ok := doc["proxy-groups"].([]any)
	if !ok {
		return nil
	}
	names := make([]string, 0, len(raw))
	for _, item := range raw {
		group, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if name, _ := group["name"].(string); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// configureLatency writes core latency optimizations that must apply in every
// mode (interception on or off), matching FlClash's tcp-concurrent/unified-delay.
func configureLatency(config map[string]any, options Options) error {
	if options.TCPConcurrent {
		config["tcp-concurrent"] = true
	}
	if options.UnifiedDelay {
		config["unified-delay"] = true
	}
	return nil
}

func configureTransparentProxy(config map[string]any, options Options) error {
	mode := options.TransparentMode
	if mode == "" {
		// 兼容旧调用：只看 TProxy 相关字段。
		if !options.FakeIPDNS && options.TProxyPort == 0 && options.DNSPort == 0 {
			return nil
		}
		mode = TransparentTProxy
	}
	switch mode {
	case TransparentTProxy, TransparentTun, TransparentRedirect:
	default:
		return fmt.Errorf("configbuilder: unsupported transparent mode %q", mode)
	}
	config["allow-lan"] = true
	config["bind-address"] = "*"
	if options.MixedPort != 0 {
		config["mixed-port"] = options.MixedPort
	}
	switch mode {
	case TransparentTProxy:
		if !options.FakeIPDNS || options.TProxyPort == 0 || options.DNSPort == 0 {
			return errors.New("configbuilder: TProxy and fake-ip DNS must be configured together")
		}
		if options.TProxyMark == 0 || options.CoreRoutingMark == 0 || options.TProxyMark == options.CoreRoutingMark {
			return errors.New("configbuilder: TProxy and core routing marks must be distinct and non-zero")
		}
		config["tproxy-port"] = options.TProxyPort
		config["routing-mark"] = options.CoreRoutingMark
	case TransparentTun:
		stack := options.TunStack
		switch stack {
		case "":
			stack = "system"
		case "system", "gvisor", "mixed":
		default:
			return fmt.Errorf("configbuilder: unsupported tun stack %q", stack)
		}
		tun := map[string]any{
			"enable":                true,
			"stack":                 stack,
			"auto-route":            true,
			"auto-detect-interface": true,
			"dns-hijack":            []any{"any:53"},
		}
		if options.TunDevice != "" {
			tun["device"] = options.TunDevice
		}
		config["tun"] = tun
	case TransparentRedirect:
		if options.RedirPort == 0 {
			return errors.New("configbuilder: REDIRECT port is required in redirect mode")
		}
		config["redir-port"] = options.RedirPort
	}
	// DNS：三种模式的客户端 DNS 都走内核 fake-ip（tun 由 dns-hijack 接管，
	// tproxy/redirect 由防火墙脚本把 53 端口引流过来）。
	if options.DNSPort == 0 {
		return errors.New("configbuilder: fake-ip DNS port is required for transparent proxying")
	}
	dns, ok := config["dns"].(map[string]any)
	if !ok || dns == nil {
		dns = map[string]any{}
		config["dns"] = dns
	}
	dns["enable"] = true
	dns["listen"] = fmt.Sprintf(":%d", options.DNSPort)
	dns["enhanced-mode"] = "fake-ip"
	if _, exists := dns["fake-ip-range"]; !exists {
		dns["fake-ip-range"] = "198.18.0.1/16"
	}
	if options.EnableIPv6 {
		config["ipv6"] = true
		dns["ipv6"] = true
		if _, exists := dns["fake-ip-range6"]; !exists {
			dns["fake-ip-range6"] = "fc00::/16"
		}
	}
	return nil
}

// FakeIPRanges extracts the effective fake-ip CIDRs from a built config.
// The firewall feeds them to its bypass rules, which must never swallow
// fake-ip destinations: those carry domain-based routing and have to reach the
// core. An empty string means that family has no fake-ip, in which case the
// caller leaves the firewall script's conservative default in place.
func FakeIPRanges(config []byte) (ipv4, ipv6 string) {
	var parsed struct {
		DNS struct {
			EnhancedMode string `yaml:"enhanced-mode"`
			Range        any    `yaml:"fake-ip-range"`
			Range6       any    `yaml:"fake-ip-range6"`
		} `yaml:"dns"`
	}
	if err := yaml.Unmarshal(config, &parsed); err != nil {
		return "", ""
	}
	if parsed.DNS.EnhancedMode != "fake-ip" {
		// redir-host keeps real destinations, so a fake-ip guard would be a
		// no-op; returning empty lets the script fall back to its default.
		return "", ""
	}
	return normalizeCIDRList(parsed.DNS.Range), normalizeCIDRList(parsed.DNS.Range6)
}

// normalizeCIDRList accepts the single-string or list form upstream configs
// use and returns comma-separated network addresses (the form nftables sets
// expect). Unparsable entries are skipped so one typo cannot drop the guard.
func normalizeCIDRList(value any) string {
	var items []string
	switch typed := value.(type) {
	case string:
		items = strings.Split(typed, ",")
	case []any:
		for _, item := range typed {
			if text, ok := item.(string); ok {
				items = append(items, text)
			}
		}
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(item); err == nil {
			result = append(result, network.String())
			continue
		}
		if net.ParseIP(item) != nil {
			result = append(result, item)
		}
	}
	return strings.Join(result, ",")
}

func injectLFExpDevices(config map[string]any, options Options) error {
	proxies, ok := config["proxies"].([]any)
	if !ok {
		return ErrInvalidSubscription
	}
	for _, rawProxy := range proxies {
		proxy, ok := rawProxy.(map[string]any)
		if !ok {
			return ErrInvalidSubscription
		}
		if proxyType, _ := proxy["type"].(string); proxyType == "lfexp" {
			proxy["device-id"] = options.DeviceID
			proxy["device-name"] = options.DeviceName
			if ca, _ := proxy["ca"].(string); shouldResolveCA(ca, options.CertificateDir) {
				proxy["ca"] = filepath.Join(options.CertificateDir, ca)
			}
		}
	}
	return nil
}

func shouldResolveCA(ca, certificateDir string) bool {
	return ca != "" && certificateDir != "" && !filepath.IsAbs(ca) && !strings.Contains(ca, "://")
}

func selectOutboundMode(config map[string]any, mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = ModeSplit
	}
	var groupsKey, rulesKey string
	switch mode {
	case ModeSimple, ModeGlobal:
		groupsKey = "lfexp-simple-proxy-groups"
		rulesKey = "lfexp-simple-rules"
		if mode == ModeGlobal {
			config["mode"] = "global"
		} else {
			config["mode"] = "rule"
		}
	case ModeSplit:
		groupsKey = "lfexp-split-proxy-groups"
		rulesKey = "lfexp-split-rules"
		config["mode"] = "rule"
	default:
		return ErrInvalidMode
	}
	groups, groupsOK := config[groupsKey]
	rules, rulesOK := config[rulesKey]
	if !groupsOK || !rulesOK {
		return fmt.Errorf("%w: missing panel configuration for %s mode", ErrInvalidSubscription, mode)
	}
	config["proxy-groups"] = groups
	config["rules"] = rules
	if mode == ModeSplit {
		if providers, ok := config["lfexp-split-rule-providers"]; ok {
			config["rule-providers"] = providers
		}
	}
	return nil
}

// dohBlockSuffixes 是需要阻断的 DoH（DNS over HTTPS）提供商域名后缀。
//
// 背景：客户端一旦启用加密 DNS（如 Chrome/Edge 的「安全 DNS」），就会用
// HTTPS(443) 自行解析域名，完全绕过内核 fake-ip。内核只能看到真实 IP，
// 域名分流规则全部失效（退化为按 IP 匹配或落到 Match 兜底），典型表现是
// 「在 YouTube 分组里选了节点，但视频流量实际走了默认组」。
//
// 把这些域名 REJECT 后，浏览器检测到 DoH 不可用会**自动回落到系统 DNS**，
// 从而重新走内核 fake-ip。
//
// 重要边界（务必保持）：
//   - **只针对 DoH 域名（HTTPS/443）**，不涉及 DoT(853) —— 配置文件里的
//     私有 DoT 上游（proxy-server-nameserver 的 tls://…:853）必须可用。
//   - **不封任何 IP 地址**：1.1.1.1 / 8.8.8.8 等同时是 CDN 入口，封了会误伤
//     正常网站访问。
//   - mihomo 的 rules 只作用于**入站连接**（客户端流量）；内核自身发起的
//     DNS 上游查询（含 fallback 里的 DoH/DoT）不经过规则匹配，不受影响。
var dohBlockSuffixes = []string{
	// ── 境外主流 DoH ─────────────────────────────────────────────
	"cloudflare-dns.com", // chrome./mozilla.cloudflare-dns.com
	"dns.google",         // Google DoH
	"dns.quad9.net",
	"doh.opendns.com",
	"adguard-dns.com",
	"adguard-dns.io",
	"dns.adguard.com",
	"dns.sb",            // 含 doh.dns.sb
	"nextdns.io",        // 含 dns.nextdns.io
	"cleanbrowsing.org", // 含 doh.cleanbrowsing.org
	"doh.mullvad.net",
	"controld.com",
	"dnsoverhttps.net",
	"doh.li",
	"ffmuc.net",
	"rubyfish.cn",
	"doh.powerdns.org",
	"dns.digitale-gesellschaft.ch",
	"doh.libredns.gr",
	"sdns.fr",
	"doh.applied-privacy.net",
	"dnscrypt.info",
	"doh.crypto.sx",
	// ── 国内 DoH（同样会绕过内核解析，一并阻断）──────────────────
	"doh.pub",
	"dns.pub",
	"doh.alidns.com",
	"doh.360.cn",
	"doh.tencent.com",
	"dot.pub",
}

// quicBlockRule 阻断 QUIC（HTTP/3 的 UDP 443）。
//
// 为什么在路由侧禁 QUIC：
//   - 内网的 QUIC 是 UDP，经 lfexp 隧道时封装为隧道内的一条 UDP 流；UDP 流
//     丢包会阻塞整条 TCP 隧道（队头阻塞），抖动明显；
//   - 禁掉后浏览器/APP 自动回落 TCP/TLS，隧道内呈现为会话复用的普通 TCP 流，
//     模式更常规、统计与分流也更可控。
//
// 边界：只匹配 UDP + DST-PORT 443 —— DoT(853) / DoQ 不涉及，TCP 443 与任何
// 具体 IP 都不受影响。
//
// 关于“特征”的说明：lfexp 隧道本身即 TCP，链路观察者看到的永远是
// “客户端 ⇄ 入口”的加密 TCP 流，内网 UDP 从不以 UDP 出现在链路层；
// 因此本项不改变链路层协议特征，只改变隧道内的封装形式。
// 语法参考 mihomo 逻辑规则：AND,((子规则),(子规则)),目标
// （NETWORK 取值大小写不敏感，实测 rules/common/network_type.go）。
const quicBlockRule = "AND,((NETWORK,UDP),(DST-PORT,443)),REJECT"

// configureQUICBlock 把 QUIC 阻断规则插到 rules 最前面。
// BlockQUIC 关闭时静默跳过，保持与旧版本完全一致的行为。
func configureQUICBlock(config map[string]any, options Options) error {
	if !options.BlockQUIC {
		return nil
	}
	raw, ok := config["rules"].([]any)
	if !ok {
		return errors.New("configbuilder: rules must be a list to inject QUIC block")
	}
	blocked := make([]any, 0, len(raw)+1)
	blocked = append(blocked, quicBlockRule)
	config["rules"] = append(blocked, raw...)
	return nil
}

// configureDoHBlock 将 DoH 阻断规则插到 rules 最前面（优先命中 REJECT）。
// BlockDoH 关闭时静默跳过，保持与旧版本完全一致的行为。
func configureDoHBlock(config map[string]any, options Options) error {
	if !options.BlockDoH {
		return nil
	}
	raw, ok := config["rules"].([]any)
	if !ok {
		return errors.New("configbuilder: rules must be a list to inject DoH block")
	}
	blocked := make([]any, 0, len(dohBlockSuffixes)+len(raw))
	for _, suffix := range dohBlockSuffixes {
		blocked = append(blocked, "DOMAIN-SUFFIX,"+suffix+",REJECT")
	}
	config["rules"] = append(blocked, raw...)
	return nil
}
