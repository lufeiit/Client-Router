package lanaddr

import (
	"net"
	"testing"
)

func TestIsVirtualInterface(t *testing.T) {
	virtual := []string{"docker0", "podman0", "cni0", "veth1a2b3c", "virbr0", "vmnet8", "tun0", "tap0", "wg0", "tailscale0", "ztabc", "flannel.1", "br-0123456789ab"}
	for _, name := range virtual {
		if !isVirtualInterface(name) {
			t.Errorf("isVirtualInterface(%q) = false, want true", name)
		}
	}
	// Real LAN devices must never be filtered: OpenWrt's bridge is br-lan and
	// the others are ordinary NIC names.
	physical := []string{"eth0", "eth1", "enp1s0", "br-lan", "br0", "wlan0", "wlx001122334455", "lan", "wan"}
	for _, name := range physical {
		if isVirtualInterface(name) {
			t.Errorf("isVirtualInterface(%q) = true, want false", name)
		}
	}
}

// TestLanRank pins the detection order. The one-armed case is the important
// one: a router whose LAN and default route share a single interface (旁路由)
// would otherwise be detected as "no LAN".
func TestLanRank(t *testing.T) {
	cases := []struct {
		name    string
		iface   string
		wan     string
		private bool
		want    int
	}{
		{"two-nic LAN side", "br-lan", "eth1", true, 1},
		{"one-armed router", "eth0", "eth0", true, 2},
		{"public LAN numbering", "lan0", "eth1", false, 3},
		{"WAN with public address", "eth1", "eth1", false, 0},
		{"docker bridge", "docker0", "eth1", true, 0},
		{"docker compose bridge", "br-0123456789ab", "eth1", true, 0},
		{"empty name", "", "eth1", true, 0},
	}
	for _, testCase := range cases {
		if got := lanRank(testCase.iface, testCase.wan, testCase.private); got != testCase.want {
			t.Errorf("lanRank(%q, wan=%q, private=%v) = %d, want %d", testCase.iface, testCase.wan, testCase.private, got, testCase.want)
		}
	}
}

// LANInterfaces has to return usable interface names on real hosts. When the
// test host has no eligible interface the check is skipped rather than failed,
// because that is an environment property, not a code defect.
func TestLANInterfacesReturnsEligible(t *testing.T) {
	names, err := LANInterfaces()
	if err != nil {
		t.Skipf("no eligible interface on this host: %v", err)
	}
	if len(names) == 0 {
		t.Fatal("LANInterfaces() returned no names and no error")
	}
	available, err := net.Interfaces()
	if err != nil {
		t.Fatalf("net.Interfaces(): %v", err)
	}
	known := map[string]net.Interface{}
	for _, iface := range available {
		known[iface.Name] = iface
	}
	for _, name := range names {
		iface, ok := known[name]
		if !ok {
			t.Fatalf("LANInterfaces() returned unknown interface %q", name)
		}
		if iface.Flags&net.FlagLoopback != 0 {
			t.Fatalf("LANInterfaces() returned loopback %q", name)
		}
		if isVirtualInterface(name) {
			t.Fatalf("LANInterfaces() returned virtual interface %q", name)
		}
		if iface.Flags&net.FlagUp == 0 {
			t.Fatalf("LANInterfaces() returned a down interface %q", name)
		}
	}
}
