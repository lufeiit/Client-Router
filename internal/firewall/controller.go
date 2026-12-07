// Package firewall runs the project-owned platform firewall script with a
// typed configuration and guarantees cleanup is idempotent.
package firewall

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// CommonProxyPorts is the destination-port whitelist intercepted when the
// "only proxy common ports" switch is on. Mirrors ShellCrash's multiport
// default so browsing/mail/HTTPS keep working while P2P's random high ports
// stay direct.
const CommonProxyPorts = "22,80,443,8080,8443"

// DefaultP2PUDPThreshold is the per-device UDP concurrency above which a device
// may be treated as P2P/download traffic and its UDP bypasses the core. The
// guard also requires a spread of distinct public peers (see peerFloor): flow
// count alone misfires on ordinary traffic — measured on a real LAN
// (2026-09-24) a Mac held 117 UDP conntrack entries that were all dport=53 DNS
// lookups towards 4 peers.
const DefaultP2PUDPThreshold = 120

// CommonPortsFor resolves the whitelist handed to the firewall script from the
// persisted switch. It is **off** by default: real users reach all kinds of
// ports, so the whitelist is an opt-in extra restriction rather than the P2P
// protection (the UDP concurrency threshold and the core's socket cap handle
// that). A non-empty PROXY_COMMON_PORTS environment variable overrides both.
func CommonPortsFor(enabled *bool) string {
	if override, ok := os.LookupEnv("PROXY_COMMON_PORTS"); ok {
		return strings.TrimSpace(override)
	}
	if enabled != nil && *enabled {
		return CommonProxyPorts
	}
	return ""
}

// Config supplies only numeric marks/ports and a validated LAN interface to
// the OpenWrt firewall script.
type Config struct {
	Script            string
	LANInterface      string
	TProxyPort        uint16
	DNSPort           uint16
	TProxyMark        uint32
	RouteTable        uint
	// RedirPort is the nat REDIRECT target port used by the redirect-mode
	// firewall script (mihomo redir-port). Zero when the mode does not use it.
	RedirPort         uint16
	// Mode is the transparent interception mode (tproxy/tun/redirect); the
	// firewall script uses it to pick its rule set.
	Mode              string
	EnableIPv6        bool
	IPv6RouteTable    uint
	ClientIncludeIPv4 string
	ClientExcludeIPv4 string
	ClientIncludeIPv6 string
	ClientExcludeIPv6 string
	// ClientIncludeMAC/ClientExcludeMAC carry the MAC entries of the device
	// policy (comma-separated). A MAC entry covers both address families.
	ClientIncludeMAC string
	ClientExcludeMAC string
	// P2PUDPThreshold is the per-device UDP concurrency above which the device
	// is treated as P2P/download traffic and its UDP bypasses the core (0 = off).
	P2PUDPThreshold int
	// CommonPorts is the destination-port whitelist ("22,80,443"); empty
	// proxies every port. See CommonPortsFor.
	CommonPorts string
	// FakeIPCIDR4/FakeIPCIDR6 are the core's fake-ip ranges (comma-separated
	// CIDRs) taken from the config actually in force. Bypass rules must never
	// swallow fake-ip destinations, otherwise domain routing breaks. Empty
	// leaves the script's conservative default in place.
	FakeIPCIDR4 string
	FakeIPCIDR6 string
}

// Controller starts rules only after a configuration has been applied.
type Controller struct {
	mu     sync.Mutex
	config Config
	active bool
}

// New validates the immutable firewall configuration.
func New(config Config) (*Controller, error) {
	if config.Script == "" || config.LANInterface == "" || config.TProxyPort == 0 || config.DNSPort == 0 || config.TProxyMark == 0 || config.RouteTable == 0 {
		return nil, fmt.Errorf("firewall: script, LAN interface, ports, mark, and route table are required")
	}
	return &Controller{config: config}, nil
}

// Enable installs the TProxy rules once. Repeated applies are idempotent.
// ipv4/ipv6 select which address families get interception; the script
// receives PROXY_IPV4/PROXY_IPV6 (default "1" for families allowed by config)
// and only installs rules for the requested families.
func (c *Controller) Enable(ipv4, ipv6 bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active {
		return nil
	}
	if err := c.runStart(ipv4, ipv6); err != nil {
		return err
	}
	c.active = true
	return nil
}

// SetCommonPorts replaces the port whitelist used by the next start and
// reports whether the value changed.
func (c *Controller) SetCommonPorts(ports string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.config.CommonPorts == ports {
		return false
	}
	c.config.CommonPorts = ports
	return true
}

// SetFakeIPRanges replaces the fake-ip guard used by the next start and reports
// whether either value changed.
func (c *Controller) SetFakeIPRanges(ipv4, ipv6 string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	changed := c.config.FakeIPCIDR4 != ipv4 || c.config.FakeIPCIDR6 != ipv6
	c.config.FakeIPCIDR4 = ipv4
	c.config.FakeIPCIDR6 = ipv6
	return changed
}

// SetClientPolicy installs the device allow/block policy used by the next start
// and reports whether anything changed.
func (c *Controller) SetClientPolicy(policy ClientPolicy) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	changed := c.config.ClientIncludeIPv4 != clientList(policy.AllowIPv4) ||
		c.config.ClientIncludeIPv6 != clientList(policy.AllowIPv6) ||
		c.config.ClientIncludeMAC != clientList(policy.AllowMAC) ||
		c.config.ClientExcludeIPv4 != clientList(policy.BlockIPv4) ||
		c.config.ClientExcludeIPv6 != clientList(policy.BlockIPv6) ||
		c.config.ClientExcludeMAC != clientList(policy.BlockMAC)
	c.config.ClientIncludeIPv4 = clientList(policy.AllowIPv4)
	c.config.ClientIncludeIPv6 = clientList(policy.AllowIPv6)
	c.config.ClientIncludeMAC = clientList(policy.AllowMAC)
	c.config.ClientExcludeIPv4 = clientList(policy.BlockIPv4)
	c.config.ClientExcludeIPv6 = clientList(policy.BlockIPv6)
	c.config.ClientExcludeMAC = clientList(policy.BlockMAC)
	return changed
}

// SetP2PUDPThreshold replaces the P2P UDP concurrency threshold and reports
// whether it changed.
func (c *Controller) SetP2PUDPThreshold(threshold int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.config.P2PUDPThreshold == threshold {
		return false
	}
	c.config.P2PUDPThreshold = threshold
	return true
}

// runStart calls the firewall script with per-family enable flags. A family
// is only requested when the user enabled it AND the static config allows it
// (e.g. IPv6 rules require ENABLE_IPV6=1 in the script environment).
func (c *Controller) runStart(ipv4, ipv6 bool) error {
	command := exec.Command(c.config.Script, "start")
	command.Env = append(os.Environ(),
		"LAN_INTERFACE="+c.config.LANInterface,
		"TRANSPARENT_MODE="+c.config.Mode,
		"TPROXY_PORT="+strconv.Itoa(int(c.config.TProxyPort)),
		"REDIR_PORT="+strconv.Itoa(int(c.config.RedirPort)),
		"DNS_PORT="+strconv.Itoa(int(c.config.DNSPort)),
		"FWMARK="+fmt.Sprintf("0x%x", c.config.TProxyMark),
		"ROUTE_TABLE="+strconv.FormatUint(uint64(c.config.RouteTable), 10),
		"ENABLE_IPV6="+boolEnv(c.config.EnableIPv6),
		"PROXY_IPV4="+boolEnv(ipv4),
		"PROXY_IPV6="+boolEnv(ipv6 && c.config.EnableIPv6),
		"IPV6_ROUTE_TABLE="+strconv.FormatUint(uint64(c.config.IPv6RouteTable), 10),
		"CLIENT_INCLUDE_IPV4="+c.config.ClientIncludeIPv4,
		"CLIENT_EXCLUDE_IPV4="+c.config.ClientExcludeIPv4,
		"CLIENT_INCLUDE_IPV6="+c.config.ClientIncludeIPv6,
		"CLIENT_EXCLUDE_IPV6="+c.config.ClientExcludeIPv6,
		"CLIENT_INCLUDE_MAC="+c.config.ClientIncludeMAC,
		"CLIENT_EXCLUDE_MAC="+c.config.ClientExcludeMAC,
		"P2P_UDP_THRESHOLD="+strconv.Itoa(c.config.P2PUDPThreshold),
		"PROXY_COMMON_PORTS="+c.config.CommonPorts,
		"FAKE_IP_CIDR="+c.config.FakeIPCIDR4,
		"FAKE_IP_CIDR6="+c.config.FakeIPCIDR6,
	)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("firewall start failed: %w", err)
	}
	if len(output) != 0 {
		return fmt.Errorf("firewall start wrote unexpected output")
	}
	return nil
}

// Disable removes the TProxy rules. It is safe to call after a partial start.
func (c *Controller) Disable() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	err := c.run("stop")
	c.active = false
	return err
}

func (c *Controller) run(action string) error {
	command := exec.Command(c.config.Script, action)
	command.Env = append(os.Environ(),
		"LAN_INTERFACE="+c.config.LANInterface,
		"TPROXY_PORT="+strconv.Itoa(int(c.config.TProxyPort)),
		"DNS_PORT="+strconv.Itoa(int(c.config.DNSPort)),
		"FWMARK="+fmt.Sprintf("0x%x", c.config.TProxyMark),
		"ROUTE_TABLE="+strconv.FormatUint(uint64(c.config.RouteTable), 10),
		"ENABLE_IPV6="+boolEnv(c.config.EnableIPv6),
		"IPV6_ROUTE_TABLE="+strconv.FormatUint(uint64(c.config.IPv6RouteTable), 10),
		"CLIENT_INCLUDE_IPV4="+c.config.ClientIncludeIPv4,
		"CLIENT_EXCLUDE_IPV4="+c.config.ClientExcludeIPv4,
		"CLIENT_INCLUDE_IPV6="+c.config.ClientIncludeIPv6,
		"CLIENT_EXCLUDE_IPV6="+c.config.ClientExcludeIPv6,
		"CLIENT_INCLUDE_MAC="+c.config.ClientIncludeMAC,
		"CLIENT_EXCLUDE_MAC="+c.config.ClientExcludeMAC,
		"P2P_UDP_THRESHOLD="+strconv.Itoa(c.config.P2PUDPThreshold),
		"PROXY_COMMON_PORTS="+c.config.CommonPorts,
		"FAKE_IP_CIDR="+c.config.FakeIPCIDR4,
		"FAKE_IP_CIDR6="+c.config.FakeIPCIDR6,
	)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("firewall %s failed: %w", action, err)
	}
	if len(output) != 0 {
		return fmt.Errorf("firewall %s wrote unexpected output", action)
	}
	return nil
}

func boolEnv(value bool) string {
	if value {
		return "1"
	}
	return "0"
}
