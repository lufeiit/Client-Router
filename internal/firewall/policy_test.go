package firewall

import "testing"

func TestParseClientPolicySplitsEntries(t *testing.T) {
	policy, err := ParseClientPolicy(
		[]string{" 192.168.1.5 ", "192.168.1.0/24", "fd00::5", "DC:D8:7C:20:7A:9A", "192.168.1.5"},
		[]string{"192.168.1.9", "aa:bb:cc:dd:ee:01"},
	)
	if err != nil {
		t.Fatalf("ParseClientPolicy() error = %v", err)
	}
	if len(policy.AllowIPv4) != 2 || policy.AllowIPv4[0] != "192.168.1.5" || policy.AllowIPv4[1] != "192.168.1.0/24" {
		t.Fatalf("AllowIPv4 = %#v", policy.AllowIPv4)
	}
	if len(policy.AllowIPv6) != 1 || policy.AllowIPv6[0] != "fd00::5" {
		t.Fatalf("AllowIPv6 = %#v", policy.AllowIPv6)
	}
	// Lower-cased and deduped: nftables compares MACs case-insensitively and a
	// duplicate entry would emit a duplicate rule.
	if len(policy.AllowMAC) != 1 || policy.AllowMAC[0] != "dc:d8:7c:20:7a:9a" {
		t.Fatalf("AllowMAC = %#v", policy.AllowMAC)
	}
	if len(policy.BlockIPv4) != 1 || len(policy.BlockMAC) != 1 {
		t.Fatalf("block lists = %#v / %#v", policy.BlockIPv4, policy.BlockMAC)
	}
	if !policy.AllowActive() {
		t.Fatal("AllowActive() = false with a populated allow list")
	}
}

// A typo must be reported, not silently dropped: a whitelist that quietly loses
// an entry locks a device out, and a block list that loses one lets it in.
func TestParseClientPolicyRejectsInvalidEntries(t *testing.T) {
	for _, entry := range []string{"192.168.1.300", "not-an-ip", "aa:bb:cc:dd:ee", "192.168.1.0/33", "1.2.3.4/"} {
		if _, err := ParseClientPolicy([]string{entry}, nil); err == nil {
			t.Errorf("ParseClientPolicy(%q) accepted an invalid entry", entry)
		}
		if _, err := ParseClientPolicy(nil, []string{entry}); err == nil {
			t.Errorf("ParseClientPolicy(block=%q) accepted an invalid entry", entry)
		}
	}
}

func TestParseClientPolicyEmptyLists(t *testing.T) {
	policy, err := ParseClientPolicy(nil, []string{"  ", ""})
	if err != nil {
		t.Fatalf("ParseClientPolicy() error = %v", err)
	}
	if policy.AllowActive() {
		t.Fatal("AllowActive() = true with no allow entries")
	}
	if len(policy.BlockIPv4)+len(policy.BlockMAC) != 0 {
		t.Fatalf("blank entries were kept: %#v", policy)
	}
}

func TestDeviceStateAndEffective(t *testing.T) {
	policy, err := ParseClientPolicy(
		[]string{"192.168.1.0/24", "dc:d8:7c:20:7a:9a"},
		[]string{"192.168.1.19", "aa:bb:cc:dd:ee:01"},
	)
	if err != nil {
		t.Fatalf("ParseClientPolicy() error = %v", err)
	}
	cases := []struct {
		name          string
		ip, mac       string
		wantState     string
		wantEffective string
	}{
		{"allow by cidr", "192.168.1.150", "11:22:33:44:55:66", "allow", "proxy"},
		{"allow by mac beats missing ip entry", "10.0.0.7", "dc:d8:7c:20:7a:9a", "allow", "proxy"},
		{"block wins over allow", "192.168.1.19", "11:22:33:44:55:66", "block", "bypass"},
		{"block by mac", "10.0.0.7", "aa:bb:cc:dd:ee:01", "block", "bypass"},
		{"unlisted device is bypassed while the allow list is active", "10.0.0.9", "11:22:33:44:55:66", "default", "bypass"},
		{"empty identifiers", "", "", "default", "bypass"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := policy.DeviceState(testCase.ip, testCase.mac); got != testCase.wantState {
				t.Fatalf("DeviceState(%q, %q) = %q, want %q", testCase.ip, testCase.mac, got, testCase.wantState)
			}
			if got := policy.EffectiveState(testCase.ip, testCase.mac); got != testCase.wantEffective {
				t.Fatalf("EffectiveState(%q, %q) = %q, want %q", testCase.ip, testCase.mac, got, testCase.wantEffective)
			}
		})
	}
}

// Without an allow list every device keeps the proxy except the blocked ones.
func TestEffectiveStateWithoutAllowList(t *testing.T) {
	policy, err := ParseClientPolicy(nil, []string{"192.168.1.19"})
	if err != nil {
		t.Fatalf("ParseClientPolicy() error = %v", err)
	}
	if got := policy.EffectiveState("192.168.1.150", "11:22:33:44:55:66"); got != "proxy" {
		t.Fatalf("EffectiveState() = %q, want proxy", got)
	}
	if got := policy.EffectiveState("192.168.1.19", ""); got != "bypass" {
		t.Fatalf("EffectiveState(blocked) = %q, want bypass", got)
	}
}

// ApplyClientPolicy is what main.go hands to the script; it must render the
// entries as comma-separated lists (empty stays empty so the script omits rules).
func TestApplyClientPolicyRendersLists(t *testing.T) {
	policy, err := ParseClientPolicy([]string{"192.168.1.5", "dc:d8:7c:20:7a:9a"}, []string{"192.168.1.19"})
	if err != nil {
		t.Fatalf("ParseClientPolicy() error = %v", err)
	}
	var config Config
	config.ApplyClientPolicy(policy)
	if config.ClientIncludeIPv4 != "192.168.1.5" || config.ClientIncludeMAC != "dc:d8:7c:20:7a:9a" {
		t.Fatalf("include lists = %q / %q", config.ClientIncludeIPv4, config.ClientIncludeMAC)
	}
	if config.ClientExcludeIPv4 != "192.168.1.19" || config.ClientExcludeMAC != "" {
		t.Fatalf("exclude lists = %q / %q", config.ClientExcludeIPv4, config.ClientExcludeMAC)
	}
	if config.ClientIncludeIPv6 != "" {
		t.Fatalf("ClientIncludeIPv6 = %q, want empty", config.ClientIncludeIPv6)
	}
}
