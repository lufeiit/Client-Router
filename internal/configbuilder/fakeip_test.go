package configbuilder

import (
	"strings"
	"testing"
)

// The firewall feeds these CIDRs straight into nftables bypass rules: a
// destination inside the fake-ip range must stay inside the tunnel, so the
// value has to come from the config actually in force instead of a constant.
func TestFakeIPRangesReadsEffectiveConfig(t *testing.T) {
	cases := []struct {
		name     string
		config   string
		wantIPv4 string
		wantIPv6 string
	}{
		{
			name:     "default range",
			config:   "dns:\n  enhanced-mode: fake-ip\n  fake-ip-range: 198.18.0.1/16\n  fake-ip-range6: fc00::/16\n",
			wantIPv4: "198.18.0.0/16",
			wantIPv6: "fc00::/16",
		},
		{
			name:     "panel override",
			config:   "dns:\n  enhanced-mode: fake-ip\n  fake-ip-range: 198.19.0.0/16\n",
			wantIPv4: "198.19.0.0/16",
		},
		{
			name:     "redir-host has no fake-ip",
			config:   "dns:\n  enhanced-mode: redir-host\n  fake-ip-range: 198.18.0.1/16\n",
			wantIPv4: "",
		},
		{
			name:     "list form is joined",
			config:   "dns:\n  enhanced-mode: fake-ip\n  fake-ip-range:\n    - 198.18.0.0/16\n    - 198.19.0.0/16\n",
			wantIPv4: "198.18.0.0/16,198.19.0.0/16",
		},
		{
			name:     "bare address kept",
			config:   "dns:\n  enhanced-mode: fake-ip\n  fake-ip-range: 198.18.0.1\n",
			wantIPv4: "198.18.0.1",
		},
		{
			name:     "garbage skipped",
			config:   "dns:\n  enhanced-mode: fake-ip\n  fake-ip-range: not-a-cidr\n",
			wantIPv4: "",
		},
		{
			name:     "no dns block",
			config:   "mixed-port: 7890\n",
			wantIPv4: "",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ipv4, ipv6 := FakeIPRanges([]byte(testCase.config))
			if ipv4 != testCase.wantIPv4 || ipv6 != testCase.wantIPv6 {
				t.Fatalf("FakeIPRanges() = %q, %q; want %q, %q", ipv4, ipv6, testCase.wantIPv4, testCase.wantIPv6)
			}
		})
	}
}

// A malformed document must not silently drop the guard: the caller falls back
// to the script's conservative default instead.
func TestFakeIPRangesRejectsBrokenYAML(t *testing.T) {
	if ipv4, ipv6 := FakeIPRanges([]byte("\tnot: [valid")); ipv4 != "" || ipv6 != "" {
		t.Fatalf("FakeIPRanges() = %q, %q; want empty for unparsable input", ipv4, ipv6)
	}
}

// The built default must survive the round trip through FakeIPRanges, because
// that is the value the firewall receives on a stock install.
func TestFakeIPRangesFromBuiltDefault(t *testing.T) {
	built, err := Build([]byte(subscriptionFixture), Options{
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
	ipv4, ipv6 := FakeIPRanges(built)
	if ipv4 != "198.18.0.0/16" || ipv6 != "fc00::/16" {
		t.Fatalf("FakeIPRanges(built) = %q, %q; want the builder defaults", ipv4, ipv6)
	}
	if !strings.Contains(string(built), "fake-ip-range") {
		t.Fatalf("built config lost its fake-ip range:\n%s", built)
	}
}
