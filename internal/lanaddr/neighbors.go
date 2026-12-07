package lanaddr

import (
	"bytes"
	"net"
	"os"
	"regexp"
	"sort"
	"strings"
)

// macPattern matches the canonical lower-case form of an Ethernet address.
var macPattern = regexp.MustCompile(`^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)

// Neighbor is a LAN device known to the kernel.
type Neighbor struct {
	IP    string `json:"ip"`
	MAC   string `json:"mac"`
	Iface string `json:"iface"`
}

// Neighbors lists LAN devices that currently have a resolved MAC address. The
// kernel neighbour table only holds devices that talked recently, which is
// exactly the set an operator wants to choose from, and it needs no external
// command (arp/ip) to read. Results are sorted by IPv4 address so the device
// list stays stable between refreshes.
func Neighbors() []Neighbor {
	data, err := os.ReadFile("/proc/net/arp")
	if err != nil {
		return nil
	}
	var result []Neighbor
	seen := map[string]bool{}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		// IP address HW type Flags HW address Mask Device
		if len(fields) < 6 || fields[2] == "0x0" {
			continue
		}
		ip := net.ParseIP(fields[0])
		mac := strings.ToLower(fields[3])
		if ip == nil || ip.To4() == nil || !macPattern.MatchString(mac) {
			continue
		}
		if seen[fields[0]] {
			continue
		}
		seen[fields[0]] = true
		result = append(result, Neighbor{IP: ip.String(), MAC: mac, Iface: fields[5]})
	}
	sort.Slice(result, func(i, j int) bool {
		left, right := net.ParseIP(result[i].IP).To4(), net.ParseIP(result[j].IP).To4()
		return bytes.Compare(left, right) < 0
	})
	return result
}
