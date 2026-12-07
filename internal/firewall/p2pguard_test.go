package firewall

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// conntrackFixture mimics /proc/net/nf_conntrack: one line per connection with
// the original direction first, plus a reply line that must not be counted a
// second time.
const conntrackFixture = `ipv4     2 udp      17 30 src=192.168.100.19 dst=120.220.82.199 sport=31059 dport=52338 [ASSURED] mark=0 use=2
ipv4     2 udp      17 30 src=120.220.82.199 dst=192.168.100.19 sport=52338 dport=31059 [ASSURED] mark=0 use=2
ipv4     2 udp      17 29 src=192.168.100.19 dst=117.162.57.44 sport=31059 dport=28313 [ASSURED] mark=0 use=2
ipv4     2 udp      17 28 src=192.168.100.150 dst=8.8.8.8 sport=41000 dport=443 [ASSURED] mark=0 use=2
ipv4     2 tcp      6 431999 ESTABLISHED src=192.168.100.6 dst=20.205.243.166 sport=51000 dport=443 [ASSURED] mark=0 use=2
ipv4     2 udp      17 25 src=192.168.100.150 dst=1.1.1.1 sport=41001 dport=443 [ASSURED] mark=0 use=2
ipv6    10 udp      17 30 src=fd00:1::19 dst=2001:4860:4860::8888 sport=31059 dport=12345 [ASSURED] mark=0 use=2
ipv6    10 udp      17 30 src=2001:4860:4860::8888 dst=fd00:1::19 sport=12345 dport=31059 [ASSURED] mark=0 use=2
`

// mustPrefix parses a CIDR for prefix fixtures.
func mustPrefix(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatalf("ParseCIDR(%q) error = %v", cidr, err)
	}
	return network
}

// lanPrefixes builds a Prefixes source out of CIDRs.
func lanPrefixes(t *testing.T, cidrs ...string) func() []*net.IPNet {
	t.Helper()
	networks := make([]*net.IPNet, 0, len(cidrs))
	for _, cidr := range cidrs {
		networks = append(networks, mustPrefix(t, cidr))
	}
	return func() []*net.IPNet { return networks }
}

func TestCountUDPFlows(t *testing.T) {
	stats := CountUDPFlows(strings.NewReader(conntrackFixture))
	// TCP lines are ignored, and so are the reply lines: their destination is
	// the device itself, which is never a public peer.
	if stat := stats["192.168.100.19"]; stat.Flows != 2 || stat.Peers != 2 {
		t.Fatalf("192.168.100.19 = %+v, want 2 flows towards 2 peers", stat)
	}
	if stat := stats["192.168.100.150"]; stat.Flows != 2 || stat.Peers != 2 {
		t.Fatalf("192.168.100.150 = %+v, want 2 flows towards 2 peers", stat)
	}
	if stat := stats["fd00:1::19"]; stat.Flows != 1 {
		t.Fatalf("fd00:1::19 = %+v, want the IPv6 flow counted", stat)
	}
	if stat := stats["192.168.100.6"]; stat.Flows != 0 {
		t.Fatalf("TCP source counted: %+v", stat)
	}
}

func TestCountUDPFlowsIgnoresGarbage(t *testing.T) {
	stats := CountUDPFlows(strings.NewReader("udp src=not-an-ip dst=1.2.3.4\nudp without source\n\nnonsense\n"))
	if len(stats) != 0 {
		t.Fatalf("garbage produced counts: %#v", stats)
	}
}

// 真实误判复现（249，2026-09-24）：一台 Mac 在 conntrack 里躺着 117 条 UDP
// 条目，全部是 dport=53 的 DNS 查询、只有 4 个不同对端 —— 只数条数的旧实现把
// 它当成 P2P 滥用者写进旁路集合，于是这台正常设备的所有 UDP 都绕开了代理。
func TestCountUDPFlowsIgnoresDNSBurst(t *testing.T) {
	var builder strings.Builder
	for i := 0; i < 117; i++ {
		fmt.Fprintf(&builder, "ipv4     2 udp      17 29 src=192.168.100.150 dst=8.8.8.%d sport=%d dport=53 [ASSURED] mark=0 use=2\n",
			4+i%4, 40000+i)
	}
	stats := CountUDPFlows(strings.NewReader(builder.String()))
	if stat := stats["192.168.100.150"]; stat.Flows != 0 || stat.Peers != 0 {
		t.Fatalf("DNS burst counted as P2P traffic: %+v", stat)
	}
	if got := offenders(stats, 120); len(got) != 0 {
		t.Fatalf("offenders = %#v, want none for a pure DNS burst", got)
	}
}

// mDNS/SSDP 组播、内网对端与 link-local 都不是 P2P 对端。
func TestCountUDPFlowsIgnoresLocalAndMulticast(t *testing.T) {
	const fixture = `ipv4     2 udp      17 29 src=192.168.100.11 dst=224.0.0.251 sport=5353 dport=5353 [ASSURED] mark=0 use=2
ipv4     2 udp      17 29 src=192.168.100.11 dst=239.255.255.250 sport=5000 dport=1900 [ASSURED] mark=0 use=2
ipv4     2 udp      17 29 src=192.168.100.11 dst=192.168.100.50 sport=5001 dport=5001 [ASSURED] mark=0 use=2
ipv4     2 udp      17 29 src=192.168.100.11 dst=169.254.5.5 sport=5003 dport=5004 [ASSURED] mark=0 use=2
ipv6    10 udp      17 29 src=fe80::1 dst=ff02::fb sport=5353 dport=5353 [ASSURED] mark=0 use=2
`
	if stat := CountUDPFlows(strings.NewReader(fixture))["192.168.100.11"]; stat.Flows != 0 {
		t.Fatalf("local/multicast traffic counted as P2P: %+v", stat)
	}
}

func TestPeerFloorScalesWithThreshold(t *testing.T) {
	cases := map[int]int{0: 8, 20: 10, 120: 60, 3000: 1500}
	for threshold, want := range cases {
		if got := peerFloor(threshold); got != want {
			t.Errorf("peerFloor(%d) = %d, want %d", threshold, got, want)
		}
	}
}

// offenders answers "who is flooding" (LAN membership and the router's own
// addresses remain the caller's business, see Tick) —— 但两个条件必须同时满足：
// 并发高、且对端多。普通设备也有 UDP 并发高峰（DNS 突发、QUIC），只是对端很少。
func TestOffendersOrdersAndSkipsGarbage(t *testing.T) {
	stats := map[string]UDPStat{
		"192.168.100.19":  {Flows: 195, Peers: 150}, // 真 P2P
		"192.168.100.150": {Flows: 117, Peers: 4},   // DNS 突发
		"192.168.100.23":  {Flows: 200, Peers: 9},   // QUIC 到少量 CDN
		"192.168.100.7":   {Flows: 8, Peers: 8},
		"8.8.8.8":         {Flows: 900, Peers: 400},
		"not-an-ip":       {Flows: 500, Peers: 500},
	}
	result := offenders(stats, 120)
	if len(result) != 2 || result[0] != "8.8.8.8" || result[1] != "192.168.100.19" {
		t.Fatalf("offenders(120) = %#v, want the busiest two, garbage skipped", result)
	}
	// 阈值 20 → 对端下限 10：只有 9 个对端的 QUIC 设备仍不入选。
	result = offenders(stats, 20)
	if len(result) != 2 || result[0] != "8.8.8.8" || result[1] != "192.168.100.19" {
		t.Fatalf("offenders(20) = %#v, want the two devices with spread-out peers", result)
	}
}

// lanMatcher has to accept both families, including IPv6 addresses that are not
// flagged private by net.IP (a carrier-delivered GUA on the LAN).
func TestLANMatcher(t *testing.T) {
	inLAN := lanMatcher(append(lanPrefixes(t, "192.168.100.0/24", "fd00:1::/64")(), mustPrefix(t, "2409:8a00:1234::/64")))
	cases := []struct {
		ip   string
		want bool
	}{
		{"192.168.100.19", true},
		{"192.168.101.19", false},
		{"fd00:1::19", true},
		{"2409:8a00:1234::5", true},
		{"2001:4860:4860::8888", false},
	}
	for _, testCase := range cases {
		if got := inLAN(net.ParseIP(testCase.ip)); got != testCase.want {
			t.Errorf("lanMatcher(%s) = %v, want %v", testCase.ip, got, testCase.want)
		}
	}
	if inLAN(nil) {
		t.Error("lanMatcher(nil) = true")
	}
}

// Tick must write offenders into the nft set, skipping devices below the
// threshold, addresses outside the LAN, and the router itself.
func TestP2PGuardTickMarksOffenders(t *testing.T) {
	var calls [][]string
	guard := NewP2PGuard(
		func() int { return 120 },
		func() bool { return true },
	)
	guard.Locals = func() map[string]bool { return map[string]bool{"192.168.100.249": true} }
	guard.Prefixes = lanPrefixes(t, "192.168.100.0/24", "fd00:1::/64")
	guard.Sources = func() (map[string]UDPStat, error) {
		return map[string]UDPStat{
			"192.168.100.19":  {Flows: 195, Peers: 150}, // 超阈值 → 应写入
			"192.168.100.7":   {Flows: 8, Peers: 4},     // 低于阈值
			"192.168.100.150": {Flows: 117, Peers: 4},   // DNS 突发，不应写入
			"8.8.8.8":         {Flows: 900, Peers: 400}, // 公网对端（非局域网来源）
			"192.168.100.249": {Flows: 315, Peers: 200}, // 路由器自己
		}, nil
	}
	guard.Exec = func(args ...string) error {
		calls = append(calls, args)
		return nil
	}
	guard.Refresh = time.Hour

	guard.Tick()
	if len(calls) != 1 {
		t.Fatalf("nft calls = %d, want 1 (only the LAN offender)", len(calls))
	}
	joined := strings.Join(calls[0], " ")
	if !strings.Contains(joined, DefaultP2PTable) || !strings.Contains(joined, DefaultP2PSet) || !strings.Contains(joined, "192.168.100.19") {
		t.Fatalf("nft call = %q, want the bypass set element", joined)
	}
	// Second tick must not repeat the same element inside the refresh window.
	if guard.shouldMark("192.168.100.19", time.Now()) {
		t.Fatal("shouldMark() repeated inside the refresh window")
	}
}

// IPv6 devices have to land in the v6 set: an ipv6_addr element cannot be put
// into an ipv4_addr set, so a single set would break the protection for them.
func TestP2PGuardMarksIPv6IntoSeparateSet(t *testing.T) {
	type markCall struct{ set, ip string }
	var marks []markCall
	guard := NewP2PGuard(func() int { return 120 }, func() bool { return true })
	guard.Locals = func() map[string]bool { return nil }
	guard.Prefixes = lanPrefixes(t, "192.168.100.0/24", "fd00:1::/64")
	guard.Sources = func() (map[string]UDPStat, error) {
		return map[string]UDPStat{
			"192.168.100.19": {Flows: 195, Peers: 150},
			"fd00:1::19":     {Flows: 400, Peers: 300},
		}, nil
	}
	guard.Exec = func(args ...string) error {
		if len(args) != 8 {
			t.Fatalf("unexpected nft argv: %#v", args)
		}
		marks = append(marks, markCall{set: args[4], ip: args[6]})
		return nil
	}

	guard.Tick()
	if len(marks) != 2 {
		t.Fatalf("marks = %#v, want one per family", marks)
	}
	want := map[string]string{DefaultP2PSet: "192.168.100.19", DefaultP2PSetV6: "fd00:1::19"}
	for _, mark := range marks {
		if want[mark.set] != mark.ip {
			t.Errorf("mark %s -> set %s, want %v", mark.ip, mark.set, want)
		}
	}
}

// The guard must skip the router's own addresses: their outbound UDP (DNS,
// QUIC) is naturally busy, and seeing the router inside the bypass set would
// confuse whoever debugs the policy. It must still mark a real offender.
func TestP2PGuardSkipsLocalAddresses(t *testing.T) {
	var marked []string
	guard := NewP2PGuard(func() int { return 120 }, func() bool { return true })
	guard.Locals = func() map[string]bool { return map[string]bool{"192.168.100.249": true} }
	guard.Prefixes = lanPrefixes(t, "192.168.100.0/24")
	guard.Sources = func() (map[string]UDPStat, error) {
		return map[string]UDPStat{
			"192.168.100.249": {Flows: 315, Peers: 200},
			"192.168.100.19":  {Flows: 195, Peers: 150},
		}, nil
	}
	guard.Exec = func(args ...string) error {
		marked = append(marked, args[len(args)-2])
		return nil
	}

	guard.Tick()
	if len(marked) != 1 || marked[0] != "192.168.100.19" {
		t.Fatalf("marked = %#v, want only the offending device", marked)
	}
}

// A failing nft call must not remember the device, otherwise the offender would
// stay unmarked for a whole refresh window.
func TestP2PGuardForgetsOnFailure(t *testing.T) {
	guard := NewP2PGuard(func() int { return 120 }, func() bool { return true })
	guard.Exec = func(args ...string) error { return errTest }
	if err := guard.mark(DefaultP2PSet, "192.168.100.19"); err == nil {
		t.Fatal("mark() ignored the nft failure")
	}
	guard.forget("192.168.100.19")
	if !guard.shouldMark("192.168.100.19", time.Now()) {
		t.Fatal("device was remembered after a failed mark")
	}
}

// The guard must do nothing while the threshold is disabled or the proxy is off.
func TestP2PGuardTickIsInertWhenDisabled(t *testing.T) {
	var calls int
	guard := NewP2PGuard(func() int { return 0 }, func() bool { return true })
	guard.Exec = func(args ...string) error { calls++; return nil }
	guard.Tick()
	guard = NewP2PGuard(func() int { return 120 }, func() bool { return false })
	guard.Exec = func(args ...string) error { calls++; return nil }
	guard.Tick()
	if calls != 0 {
		t.Fatalf("nft calls = %d, want 0 while disabled", calls)
	}
}

var errTest = &testError{}

type testError struct{}

func (e *testError) Error() string { return "nft unavailable" }
