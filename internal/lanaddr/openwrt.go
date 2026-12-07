// Package lanaddr resolves the OpenWrt LAN address without binding an
// operational management service to WAN or wildcard interfaces.
package lanaddr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
)

// OpenWrtLANIPv4 prefers ubus runtime data and falls back to the configured
// UCI address only when ubus is not available during early boot.
func OpenWrtLANIPv4(ctx context.Context) (string, error) {
	if output, err := exec.CommandContext(ctx, "ubus", "call", "network.interface.lan", "status").Output(); err == nil {
		if address := parseUbusAddress(output); address != "" {
			return address, nil
		}
	}
	output, err := exec.CommandContext(ctx, "uci", "-q", "get", "network.lan.ipaddr").Output()
	if err != nil {
		return "", errors.New("lanaddr: unable to resolve OpenWrt LAN IPv4 through ubus or uci")
	}
	if address := validIPv4(strings.TrimSpace(string(output))); address != "" {
		return address, nil
	}
	return "", errors.New("lanaddr: OpenWrt LAN IPv4 is invalid")
}

func parseUbusAddress(output []byte) string {
	var status struct {
		IPv4Address []struct {
			Address string `json:"address"`
		} `json:"ipv4-address"`
	}
	if err := json.Unmarshal(output, &status); err != nil {
		return ""
	}
	for _, entry := range status.IPv4Address {
		if address := validIPv4(entry.Address); address != "" {
			return address
		}
	}
	return ""
}

func validIPv4(value string) string {
	ip := net.ParseIP(strings.TrimSpace(value))
	if ip == nil || ip.To4() == nil || ip.IsLoopback() || ip.IsUnspecified() {
		return ""
	}
	return ip.String()
}

// Address returns an IPv4 bind address and port suitable for net.Listen.
func Address(ip string, port uint16) (string, error) {
	if validIPv4(ip) == "" || port == 0 {
		return "", fmt.Errorf("lanaddr: invalid LAN listener address")
	}
	return net.JoinHostPort(ip, fmt.Sprintf("%d", port)), nil
}

// AddressAllowLoopback validates an explicit bind address and port, permitting
// loopback addresses for containers and local test deployments where the Web
// management listener is intentionally bound to 127.0.0.1.
func AddressAllowLoopback(ip string, port uint16) (string, error) {
	if port == 0 {
		return "", fmt.Errorf("lanaddr: invalid LAN listener address")
	}
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil || parsed.To4() == nil || parsed.IsUnspecified() {
		return "", fmt.Errorf("lanaddr: invalid LAN listener address")
	}
	return net.JoinHostPort(parsed.String(), fmt.Sprintf("%d", port)), nil
}
