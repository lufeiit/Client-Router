package firewall

import (
	"fmt"
	"net"
	"regexp"
	"strings"
)

// macEntry matches a complete Ethernet address in either case.
var macEntry = regexp.MustCompile(`^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)

// ClientPolicy is the parsed device allow/block policy. Entries may be IPv4 or
// IPv6 addresses, CIDRs, or MAC addresses; they are split per family so the
// firewall script can emit nft sets.
//
// A MAC entry is how one device is allowed for both families at once: an
// interface's MAC is visible to nftables regardless of the address family,
// while an IPv4 entry only covers IPv4 traffic.
type ClientPolicy struct {
	AllowIPv4 []string
	AllowIPv6 []string
	AllowMAC  []string
	BlockIPv4 []string
	BlockIPv6 []string
	BlockMAC  []string
}

// AllowActive reports whether the allow list restricts proxying at all.
func (p ClientPolicy) AllowActive() bool {
	return len(p.AllowIPv4) > 0 || len(p.AllowIPv6) > 0 || len(p.AllowMAC) > 0
}

// ApplyClientPolicy copies a parsed policy into the script configuration.
func (c *Config) ApplyClientPolicy(policy ClientPolicy) {
	c.ClientIncludeIPv4 = clientList(policy.AllowIPv4)
	c.ClientIncludeIPv6 = clientList(policy.AllowIPv6)
	c.ClientIncludeMAC = clientList(policy.AllowMAC)
	c.ClientExcludeIPv4 = clientList(policy.BlockIPv4)
	c.ClientExcludeIPv6 = clientList(policy.BlockIPv6)
	c.ClientExcludeMAC = clientList(policy.BlockMAC)
}

// ParseClientPolicy validates and normalises mixed device entries. Invalid
// entries are rejected instead of silently dropped: a typo in a whitelist must
// not quietly widen or narrow access.
func ParseClientPolicy(allow, block []string) (ClientPolicy, error) {
	var policy ClientPolicy
	var err error
	if policy.AllowIPv4, policy.AllowIPv6, policy.AllowMAC, err = splitClientEntries(allow); err != nil {
		return ClientPolicy{}, err
	}
	if policy.BlockIPv4, policy.BlockIPv6, policy.BlockMAC, err = splitClientEntries(block); err != nil {
		return ClientPolicy{}, err
	}
	return policy, nil
}

func splitClientEntries(entries []string) (ipv4, ipv6, macs []string, err error) {
	seen := map[string]bool{}
	for _, raw := range entries {
		entry := strings.ToLower(strings.TrimSpace(raw))
		if entry == "" || seen[entry] {
			continue
		}
		seen[entry] = true
		switch {
		case macEntry.MatchString(entry):
			macs = append(macs, entry)
		case strings.Contains(entry, "/"):
			ip, _, parseErr := net.ParseCIDR(entry)
			if parseErr != nil || ip == nil {
				return nil, nil, nil, fmt.Errorf("firewall: invalid device entry %q", strings.TrimSpace(raw))
			}
			ipv4, ipv6 = appendByFamily(ipv4, ipv6, ip, entry)
		default:
			ip := net.ParseIP(entry)
			if ip == nil {
				return nil, nil, nil, fmt.Errorf("firewall: invalid device entry %q", strings.TrimSpace(raw))
			}
			ipv4, ipv6 = appendByFamily(ipv4, ipv6, ip, entry)
		}
	}
	return ipv4, ipv6, macs, nil
}

func appendByFamily(ipv4, ipv6 []string, ip net.IP, entry string) ([]string, []string) {
	if ip.To4() != nil {
		return append(ipv4, entry), ipv6
	}
	return ipv4, append(ipv6, entry)
}

// DeviceState reports how the saved policy treats one device: "allow" (listed
// as proxied), "block" (listed as never proxied) or "default" (not listed).
// Either identifier may be empty; CIDR entries match by address, MAC entries by
// link-layer address.
func (p ClientPolicy) DeviceState(ip, mac string) string {
	ip = strings.ToLower(strings.TrimSpace(ip))
	mac = strings.ToLower(strings.TrimSpace(mac))
	parsed := net.ParseIP(ip)
	if matchesClientEntries(p.BlockIPv4, p.BlockIPv6, p.BlockMAC, ip, mac, parsed) {
		return "block"
	}
	if matchesClientEntries(p.AllowIPv4, p.AllowIPv6, p.AllowMAC, ip, mac, parsed) {
		return "allow"
	}
	return "default"
}

// EffectiveState reports what actually happens to the device's traffic:
// "proxy" or "bypass". An unlisted device is bypassed while an allow list is
// active, which is what the UI has to tell the operator.
func (p ClientPolicy) EffectiveState(ip, mac string) string {
	switch p.DeviceState(ip, mac) {
	case "allow":
		return "proxy"
	case "block":
		return "bypass"
	}
	if p.AllowActive() {
		return "bypass"
	}
	return "proxy"
}

func matchesClientEntries(ipv4, ipv6, macs []string, ip, mac string, parsed net.IP) bool {
	if mac != "" {
		for _, entry := range macs {
			if entry == mac {
				return true
			}
		}
	}
	if parsed == nil {
		return false
	}
	entries := ipv4
	if parsed.To4() == nil {
		entries = ipv6
	}
	for _, entry := range entries {
		if strings.Contains(entry, "/") {
			if _, network, err := net.ParseCIDR(entry); err == nil && network.Contains(parsed) {
				return true
			}
			continue
		}
		if entry == ip {
			return true
		}
	}
	return false
}

// clientList renders a list for the firewall script (empty stays empty).
func clientList(entries []string) string {
	return strings.Join(entries, ",")
}
