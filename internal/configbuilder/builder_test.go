package configbuilder

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const subscriptionFixture = `proxies:
  - name: LFExp A
    type: lfexp
    server: node.example.test
    port: 443
    auth-key: abcdef
    ca: LF.PEM
  - name: Direct
    type: direct
lfexp-simple-proxy-groups:
  - name: PROXY
    type: select
    proxies: [LFExp A]
lfexp-simple-rules:
  - MATCH,PROXY
lfexp-split-proxy-groups:
  - name: STREAMING
    type: select
    proxies: [LFExp A]
lfexp-split-rules:
  - DOMAIN-SUFFIX,example.test,STREAMING
  - MATCH,STREAMING
lfexp-split-rule-providers:
  test:
    type: http
    behavior: domain
    path: ./rules/test.mrs
    url: https://rules.example.test/test.mrs
`

func TestBuildSelectsSplitAndInjectsDevice(t *testing.T) {
	result, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:         "router-device",
		DeviceName:       "Router",
		OutboundMode:     ModeSplit,
		CertificateDir:   "/etc/router-lfexp/certs",
		TProxyPort:       7893,
		DNSPort:          7874,
		TProxyMark:       0x2333,
		CoreRoutingMark:  0x2334,
		FakeIPDNS:        true,
		EnableIPv6:       true,
		ControllerAddr:   "127.0.0.1:19090",
		ControllerSecret: "controller-secret",
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	assertNoExtensionKeys(t, result)
	var config map[string]any
	if err := yaml.Unmarshal(result, &config); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if config["mode"] != "rule" || config["rule-providers"] == nil {
		t.Fatalf("split config = %#v, want mode=rule and rule providers", config)
	}
	proxies := config["proxies"].([]any)
	lfexp := proxies[0].(map[string]any)
	if lfexp["device-id"] != "router-device" || lfexp["device-name"] != "Router" {
		t.Fatalf("LFExp proxy = %#v, want device metadata", lfexp)
	}
	if lfexp["ca"] != "/etc/router-lfexp/certs/LF.PEM" {
		t.Fatalf("LFExp CA = %q", lfexp["ca"])
	}
	if config["tproxy-port"] != 7893 || config["routing-mark"] != 0x2334 || config["allow-lan"] != true || config["bind-address"] != "*" {
		t.Fatalf("transparent proxy config = %#v", config)
	}
	dns := config["dns"].(map[string]any)
	if dns["enhanced-mode"] != "fake-ip" || dns["listen"] != ":7874" {
		t.Fatalf("DNS config = %#v", dns)
	}
	if config["ipv6"] != true || dns["ipv6"] != true || dns["fake-ip-range6"] != "fc00::/16" {
		t.Fatalf("IPv6 config = %#v", config)
	}
	if config["external-controller"] != "127.0.0.1:19090" || config["secret"] != "controller-secret" {
		t.Fatalf("controller config = %#v", config)
	}
}

func TestBuildRejectsIncompleteTransparentProxy(t *testing.T) {
	_, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:     "id",
		DeviceName:   "name",
		OutboundMode: ModeSplit,
		TProxyPort:   7893,
		FakeIPDNS:    true,
	})
	if err == nil || !strings.Contains(err.Error(), "must be configured together") {
		t.Fatalf("Build() error = %v, want transparent proxy configuration error", err)
	}
}

func TestBuildRejectsIdenticalTProxyAndCoreMarks(t *testing.T) {
	_, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:        "id",
		DeviceName:      "name",
		OutboundMode:    ModeSplit,
		TProxyPort:      7893,
		DNSPort:         7874,
		TProxyMark:      0x2333,
		CoreRoutingMark: 0x2333,
		FakeIPDNS:       true,
	})
	if err == nil || !strings.Contains(err.Error(), "must be distinct") {
		t.Fatalf("Build() error = %v, want mark separation error", err)
	}
}

func TestBuildTunMode(t *testing.T) {
	result, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:        "id",
		DeviceName:      "name",
		OutboundMode:    ModeSplit,
		TransparentMode: TransparentTun,
		DNSPort:         7874,
		TunStack:        "gvisor",
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var config map[string]any
	if err := yaml.Unmarshal(result, &config); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	// tun 模式不得写出 tproxy-port（内核无 TPROXY 时 mihomo 会因监听失败退出）。
	if _, exists := config["tproxy-port"]; exists {
		t.Fatalf("tun config must not set tproxy-port: %#v", config)
	}
	tun, ok := config["tun"].(map[string]any)
	if !ok {
		t.Fatalf("tun config missing: %#v", config["tun"])
	}
	if tun["enable"] != true || tun["stack"] != "gvisor" || tun["auto-route"] != true || tun["auto-detect-interface"] != true {
		t.Fatalf("tun section = %#v", tun)
	}
	if hijack, ok := tun["dns-hijack"].([]any); !ok || len(hijack) == 0 {
		t.Fatalf("tun dns-hijack = %#v, want any:53", tun["dns-hijack"])
	}
	dns, ok := config["dns"].(map[string]any)
	if !ok || dns["enhanced-mode"] != "fake-ip" || dns["listen"] != ":7874" {
		t.Fatalf("DNS config = %#v", config["dns"])
	}
	if config["allow-lan"] != true || config["bind-address"] != "*" {
		t.Fatalf("lan exposure = %#v", config)
	}
}

func TestBuildTunDefaultsToSystemStack(t *testing.T) {
	result, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:        "id",
		DeviceName:      "name",
		OutboundMode:    ModeSplit,
		TransparentMode: TransparentTun,
		DNSPort:         7874,
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var config map[string]any
	if err := yaml.Unmarshal(result, &config); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	tun := config["tun"].(map[string]any)
	if tun["stack"] != "system" {
		t.Fatalf("tun stack = %v, want system", tun["stack"])
	}
}

func TestBuildRedirectMode(t *testing.T) {
	result, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:        "id",
		DeviceName:      "name",
		OutboundMode:    ModeSplit,
		TransparentMode: TransparentRedirect,
		RedirPort:       7892,
		DNSPort:         7874,
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var config map[string]any
	if err := yaml.Unmarshal(result, &config); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if config["redir-port"] != 7892 {
		t.Fatalf("redir-port = %#v, want 7892", config["redir-port"])
	}
	if _, exists := config["tproxy-port"]; exists {
		t.Fatalf("redirect config must not set tproxy-port: %#v", config)
	}
	dns, ok := config["dns"].(map[string]any)
	if !ok || dns["enhanced-mode"] != "fake-ip" {
		t.Fatalf("DNS config = %#v", config["dns"])
	}
}

func TestBuildRejectsBadTransparentMode(t *testing.T) {
	_, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:        "id",
		DeviceName:      "name",
		OutboundMode:    ModeSplit,
		TransparentMode: "bogus",
		DNSPort:         7874,
	})
	if err == nil || !strings.Contains(err.Error(), "unsupported transparent mode") {
		t.Fatalf("Build() error = %v, want unsupported mode error", err)
	}
}

func TestBuildTunRejectsBadStack(t *testing.T) {
	_, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:        "id",
		DeviceName:      "name",
		OutboundMode:    ModeSplit,
		TransparentMode: TransparentTun,
		TunStack:        "bogus",
		DNSPort:         7874,
	})
	if err == nil || !strings.Contains(err.Error(), "unsupported tun stack") {
		t.Fatalf("Build() error = %v, want unsupported stack error", err)
	}
}

func TestBuildRedirectRequiresPort(t *testing.T) {
	_, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:        "id",
		DeviceName:      "name",
		OutboundMode:    ModeSplit,
		TransparentMode: TransparentRedirect,
		DNSPort:         7874,
	})
	if err == nil || !strings.Contains(err.Error(), "REDIRECT port") {
		t.Fatalf("Build() error = %v, want REDIRECT port error", err)
	}
}

func TestBuildRejectsIncompleteController(t *testing.T) {
	_, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:       "id",
		DeviceName:     "name",
		OutboundMode:   ModeSplit,
		ControllerAddr: "127.0.0.1:19090",
	})
	if err == nil || !strings.Contains(err.Error(), "controller address") {
		t.Fatalf("Build() error = %v, want controller error", err)
	}
}

func TestBuildSelectsSimpleAndGlobal(t *testing.T) {
	for _, mode := range []string{ModeSimple, ModeGlobal} {
		t.Run(mode, func(t *testing.T) {
			result, err := Build([]byte(subscriptionFixture), Options{DeviceID: "id", DeviceName: "name", OutboundMode: mode})
			if err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			var config map[string]any
			if err := yaml.Unmarshal(result, &config); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			wantMode := "rule"
			if mode == ModeGlobal {
				wantMode = "global"
			}
			if config["mode"] != wantMode {
				t.Fatalf("mode = %q, want %q", config["mode"], wantMode)
			}
			groups := config["proxy-groups"].([]any)
			if groups[0].(map[string]any)["name"] != "PROXY" {
				t.Fatalf("groups = %#v, want simple group", groups)
			}
		})
	}
}

func TestBuildRejectsMissingModeData(t *testing.T) {
	_, err := Build([]byte("proxies: []\n"), Options{DeviceID: "id", DeviceName: "name", OutboundMode: ModeSplit})
	if err == nil || !strings.Contains(err.Error(), "missing panel configuration") {
		t.Fatalf("Build() error = %v, want missing configuration error", err)
	}
}

func assertNoExtensionKeys(t *testing.T, result []byte) {
	t.Helper()
	if strings.Contains(string(result), "lfexp-simple-") || strings.Contains(string(result), "lfexp-split-") {
		t.Fatalf("final configuration contains LFExp control fields: %s", result)
	}
}

func TestBuildInjectsGeoURLsForLiteMode(t *testing.T) {
	result, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:       "router-device",
		DeviceName:     "Router",
		OutboundMode:   ModeSplit,
		CertificateDir: "/etc/router-lfexp/certs",
		GeoURLs: map[string]string{
			"geoip":   "https://example.test/geoip-lite.dat",
			"mmdb":    "https://example.test/geoip-lite.metadb",
			"geosite": "https://example.test/geosite-lite.dat",
		},
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var config map[string]any
	if err := yaml.Unmarshal(result, &config); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	geox, ok := config["geox-url"].(map[string]any)
	if !ok {
		t.Fatalf("geox-url missing in config: %#v", config)
	}
	if geox["geoip"] != "https://example.test/geoip-lite.dat" ||
		geox["mmdb"] != "https://example.test/geoip-lite.metadb" ||
		geox["geosite"] != "https://example.test/geosite-lite.dat" {
		t.Fatalf("geox-url = %#v, want lite overrides", geox)
	}
}

func TestBuildNoGeoURLsLeavesConfigClean(t *testing.T) {
	result, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:       "router-device",
		DeviceName:     "Router",
		OutboundMode:   ModeSplit,
		CertificateDir: "/etc/router-lfexp/certs",
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if strings.Contains(string(result), "geox-url") {
		t.Fatalf("geox-url should not be injected without GeoURLs: %s", result)
	}
}

// rulesOf 用给定 Options 构建配置并取回最终 rules 列表。
func rulesOf(t *testing.T, options Options) []any {
	t.Helper()
	result, err := Build([]byte(subscriptionFixture), options)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var config map[string]any
	if err := yaml.Unmarshal(result, &config); err != nil {
		t.Fatalf("unmarshal final config: %v", err)
	}
	rules, ok := config["rules"].([]any)
	if !ok {
		t.Fatalf("rules missing: %#v", config["rules"])
	}
	return rules
}

// DoH 阻断：规则插在最前、全部是 DOMAIN-SUFFIX…REJECT，原始规则顺序保持不变。
func TestBuildInjectsDoHBlock(t *testing.T) {
	base := Options{DeviceID: "d", DeviceName: "n", OutboundMode: ModeSplit}

	off := rulesOf(t, base)
	on := rulesOf(t, Options{DeviceID: "d", DeviceName: "n", OutboundMode: ModeSplit, BlockDoH: true})

	if len(off) != 2 {
		t.Fatalf("BlockDoH=false 时 rules 应保持订阅原样(2 条)，实际 %d", len(off))
	}
	if want := len(off) + len(dohBlockSuffixes); len(on) != want {
		t.Fatalf("BlockDoH=true 时 rules 应为 %d 条，实际 %d", want, len(on))
	}
	for i, suffix := range dohBlockSuffixes {
		want := "DOMAIN-SUFFIX," + suffix + ",REJECT"
		if got, _ := on[i].(string); got != want {
			t.Fatalf("rules[%d] = %q，期望 %q", i, got, want)
		}
	}
	for i, orig := range off {
		if on[len(dohBlockSuffixes)+i] != orig {
			t.Fatalf("原始规则第 %d 条被改动：%v != %v", i, on[len(dohBlockSuffixes)+i], orig)
		}
	}
}

// 关键边界：DoH 阻断只允许是 DOMAIN-SUFFIX，不得出现端口/IP 类规则，
// 从而保证完全不触碰 DoT(853) 与任何 IP 地址。
func TestDoHBlockTouchesNeitherDoTPortNorIP(t *testing.T) {
	rules := rulesOf(t, Options{DeviceID: "d", DeviceName: "n", OutboundMode: ModeSplit, BlockDoH: true})
	for i := 0; i < len(dohBlockSuffixes); i++ {
		rule, _ := rules[i].(string)
		if !strings.HasPrefix(rule, "DOMAIN-SUFFIX,") {
			t.Fatalf("DoH 阻断只能使用 DOMAIN-SUFFIX，实际: %s", rule)
		}
		for _, forbidden := range []string{"DST-PORT", "SRC-PORT", "IP-CIDR", "IP-CIDR6", "853", "GEOIP", "MATCH"} {
			if strings.Contains(rule, forbidden) {
				t.Fatalf("DoH 阻断不应包含 %q（会波及 DoT/IP）：%s", forbidden, rule)
			}
		}
	}
	// 私有 DoT 上游域名不得被阻断（配置文件里 proxy-server-nameserver 依赖它们）。
	for _, upstream := range []string{"103.236.85.159", "211.101.233.59", "154.219.96.38"} {
		for i := 0; i < len(dohBlockSuffixes); i++ {
			if strings.Contains(rules[i].(string), upstream) {
				t.Fatalf("DoT 上游 %s 不应出现在阻断列表: %s", upstream, rules[i])
			}
		}
	}
}

// 默认（零值 Options）不得注入 DoH 阻断，保证对既有行为零影响。
func TestBuildDoHBlockDisabledByDefault(t *testing.T) {
	rules := rulesOf(t, Options{DeviceID: "d", DeviceName: "n", OutboundMode: ModeSplit})
	if len(rules) != 2 {
		t.Fatalf("零值 Options 不应注入 DoH 阻断，rules=%d", len(rules))
	}
	if rules[0] != "DOMAIN-SUFFIX,example.test,STREAMING" {
		t.Fatalf("首条规则应为订阅原规则，实际 %v", rules[0])
	}
}

// QUIC 阻断：注入且仅注入一条规则，并且位于最前面。
func TestBuildInjectsQUICBlock(t *testing.T) {
	base := Options{DeviceID: "d", DeviceName: "n", OutboundMode: ModeSplit}
	off := rulesOf(t, base)
	on := rulesOf(t, Options{DeviceID: "d", DeviceName: "n", OutboundMode: ModeSplit, BlockQUIC: true})

	if len(on) != len(off)+1 {
		t.Fatalf("BlockQUIC=true 时 rules 应比原来多 1 条：%d -> %d", len(off), len(on))
	}
	if on[0] != quicBlockRule {
		t.Fatalf("rules[0] = %v，期望 %s", on[0], quicBlockRule)
	}
	for i, orig := range off {
		if on[i+1] != orig {
			t.Fatalf("原始规则第 %d 条被改动：%v != %v", i, on[i+1], orig)
		}
	}
}

// QUIC 阻断的边界：只精确匹配 UDP + 443，不得出现 853/TCP/域名/IP 等关键字。
func TestQUICBlockOnlyTouchesUDP443(t *testing.T) {
	for _, forbidden := range []string{"853", "TCP", "IP-CIDR", "GEOIP", "MATCH", "DOMAIN", "RULESET", "SUB-RULE", "53,"} {
		if strings.Contains(quicBlockRule, forbidden) {
			t.Fatalf("QUIC 阻断规则不应包含 %q：%s", forbidden, quicBlockRule)
		}
	}
	if !strings.Contains(quicBlockRule, "NETWORK,UDP") || !strings.Contains(quicBlockRule, "DST-PORT,443") {
		t.Fatalf("QUIC 阻断规则必须精确匹配 UDP+443：%s", quicBlockRule)
	}
	// 顺带守住 DoQ(853/UDP) —— 用户明确要求不影响 DoT 相关设置。
	if strings.Contains(quicBlockRule, "853") {
		t.Fatal("QUIC 阻断不得触及 DoQ(853)")
	}
}

// 两个开关同时开启时的最终顺序：QUIC 最前、DoH 次之、订阅原规则随后。
func TestBuildQUICAndDoHBlockOrder(t *testing.T) {
	rules := rulesOf(t, Options{DeviceID: "d", DeviceName: "n", OutboundMode: ModeSplit, BlockDoH: true, BlockQUIC: true})
	if len(rules) != 2+len(dohBlockSuffixes)+1 {
		t.Fatalf("rules 数量不符：%d", len(rules))
	}
	if rules[0] != quicBlockRule {
		t.Fatalf("首条应为 QUIC 阻断，实际 %v", rules[0])
	}
	first, _ := rules[1].(string)
	if !strings.HasPrefix(first, "DOMAIN-SUFFIX,") || !strings.HasSuffix(first, ",REJECT") {
		t.Fatalf("第二条起应为 DoH 阻断，实际 %v", rules[1])
	}
	if last, _ := rules[len(rules)-1].(string); last != "MATCH,STREAMING" {
		t.Fatalf("最后一条应为订阅原规则，实际 %v", rules[len(rules)-1])
	}
}

// TestBuildMergesLocalHosts 守住「面板里配置的域名覆盖」确实写进内核顶层 hosts：
// 订阅自带的条目保留，同名时以用户配置为准（用户改的应能覆盖服务商下发的）。
func TestBuildMergesLocalHosts(t *testing.T) {
	subscription := "hosts:\n  panel.example.test: 10.9.9.9\n  router.lan: 1.1.1.1\n" + subscriptionFixture
	result, err := Build([]byte(subscription), Options{
		DeviceID:         "router-device",
		DeviceName:       "Router",
		OutboundMode:     ModeSplit,
		CertificateDir:   "/etc/router-lfexp/certs",
		TProxyPort:       7893,
		DNSPort:          7874,
		TProxyMark:       0x2333,
		CoreRoutingMark:  0x2334,
		FakeIPDNS:        true,
		ControllerAddr:   "127.0.0.1:19090",
		ControllerSecret: "controller-secret",
		LocalHosts:       map[string]string{"router.lan": "192.168.1.1", "*.lan": "10.0.0.1"},
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(result, &parsed); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	hosts, _ := parsed["hosts"].(map[string]any)
	if hosts == nil {
		t.Fatalf("hosts missing from built config: %s", result)
	}
	if got := hosts["panel.example.test"]; got != "10.9.9.9" {
		t.Fatalf("subscription host lost: %v", got)
	}
	if got := hosts["router.lan"]; got != "192.168.1.1" {
		t.Fatalf("user host not applied (override): %v", got)
	}
	if got := hosts["*.lan"]; got != "10.0.0.1" {
		t.Fatalf("wildcard host not applied: %v", got)
	}
}

// TestBuildWithoutLocalHostsKeepsSubscriptionHosts 确认没配置时不写空 hosts。
func TestBuildWithoutLocalHostsKeepsSubscriptionHosts(t *testing.T) {
	result, err := Build([]byte(subscriptionFixture), Options{
		DeviceID:         "router-device",
		DeviceName:       "Router",
		OutboundMode:     ModeSplit,
		CertificateDir:   "/etc/router-lfexp/certs",
		TProxyPort:       7893,
		DNSPort:          7874,
		TProxyMark:       0x2333,
		CoreRoutingMark:  0x2334,
		FakeIPDNS:        true,
		ControllerAddr:   "127.0.0.1:19090",
		ControllerSecret: "controller-secret",
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(result, &parsed); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if _, ok := parsed["hosts"]; ok {
		t.Fatalf("unexpected hosts key without LocalHosts: %s", result)
	}
}
