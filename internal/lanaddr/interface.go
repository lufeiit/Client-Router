package lanaddr

import (
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"sort"
	"strings"
)

// dockerBridge matches the interface names Docker/libvirt-style tooling
// generates (br-0123456789ab). OpenWrt's LAN bridge is br-lan and must be kept,
// which is why a prefix check alone is not enough.
var dockerBridge = regexp.MustCompile(`^br-[0-9a-f]{12}$`)

// LANInterfaces reports the interfaces that carry LAN traffic. They are
// detected rather than configured so the router survives a NIC or bridge
// rename (eth0/enp1s0/br-lan/wlan0) and multi-segment LANs keep working.
//
// Ranking (see lanRank) prefers a private-address interface that is not the
// default route, which is the two-NIC router layout. A one-armed router
// (旁路由) keeps its LAN and its default route on the same interface; that
// layout is the second choice so it keeps working. Interfaces sharing the best
// rank are all returned, sorted, so multi-segment LANs are covered.
func LANInterfaces() ([]string, error) {
	wan := defaultRouteInterface()
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("lanaddr: enumerate interfaces: %w", err)
	}
	candidates := map[int][]string{}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		hasIPv4, hasPrivate := false, false
		for _, address := range addresses {
			network, ok := address.(*net.IPNet)
			if !ok || network.IP.To4() == nil {
				continue
			}
			hasIPv4 = true
			if network.IP.IsPrivate() {
				hasPrivate = true
			}
		}
		if !hasIPv4 {
			continue
		}
		if rank := lanRank(iface.Name, wan, hasPrivate); rank > 0 {
			candidates[rank] = append(candidates[rank], iface.Name)
		}
	}
	for rank := 1; rank <= 3; rank++ {
		if names := candidates[rank]; len(names) > 0 {
			sort.Strings(names)
			return names, nil
		}
	}
	return nil, errors.New("lanaddr: no LAN interface detected; set the LAN interface explicitly")
}

// lanRank ranks a candidate interface: 1 is the preferred two-NIC LAN side,
// 2 a one-armed router whose LAN and default route share an interface, 3 a LAN
// numbered out of a public range. 0 means "not a candidate at all".
func lanRank(name, wan string, private bool) int {
	if name == "" || isVirtualInterface(name) {
		return 0
	}
	switch {
	case private && name != wan:
		return 1
	case private:
		return 2
	case name != wan:
		return 3
	default:
		return 0
	}
}

// isVirtualInterface filters devices that never carry the user's LAN.
func isVirtualInterface(name string) bool {
	switch name {
	case "docker0", "podman0", "cni0", "dummy0":
		return true
	}
	for _, prefix := range []string{"veth", "virbr", "vmnet", "tun", "tap", "wg", "tailscale", "zt", "flannel", "kube", "cni"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return dockerBridge.MatchString(name)
}

// defaultRouteInterface returns the interface holding the IPv4 default route,
// read from /proc so no external command (or extra dependency) is required.
func defaultRouteInterface() string {
	data, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		// Iface Destination Gateway ...
		if len(fields) < 2 || fields[1] != "00000000" {
			continue
		}
		return fields[0]
	}
	return ""
}
