package firewall

import (
	"strings"
	"testing"
)

// TestCommonPortsForDefaultsToOff pins the product default: the whitelist is an
// opt-in extra restriction, because real users reach arbitrary ports. Absent
// state (nil) therefore means "proxy every port", and only an explicit switch
// turns the whitelist on.
func TestCommonPortsForDefaultsToOff(t *testing.T) {
	if got := CommonPortsFor(nil); got != "" {
		t.Fatalf("nil state: got %q want empty (proxy every port)", got)
	}
	off := false
	if got := CommonPortsFor(&off); got != "" {
		t.Fatalf("off: got %q want empty", got)
	}
	on := true
	if got := CommonPortsFor(&on); got != CommonProxyPorts {
		t.Fatalf("on: got %q want %q", got, CommonProxyPorts)
	}
}

func TestCommonPortsForEnvOverride(t *testing.T) {
	off := false
	t.Setenv("PROXY_COMMON_PORTS", " 1234,5678 ")
	if got := CommonPortsFor(&off); got != "1234,5678" {
		t.Fatalf("override: got %q want %q", got, "1234,5678")
	}
	// An explicitly empty override disables the whitelist even when the user
	// switch is on (escape hatch for a panel that needs odd ports proxied).
	t.Setenv("PROXY_COMMON_PORTS", "")
	on := true
	if got := CommonPortsFor(&on); got != "" {
		t.Fatalf("empty override: got %q want empty", got)
	}
}

// TestCommonProxyPortsCoversBrowsing guards against a whitelist edit that
// silently breaks normal web/mail traffic.
func TestCommonProxyPortsCoversBrowsing(t *testing.T) {
	padded := "," + CommonProxyPorts + ","
	for _, port := range []string{"22", "80", "443"} {
		if !strings.Contains(padded, ","+port+",") {
			t.Fatalf("whitelist %q is missing port %s", CommonProxyPorts, port)
		}
	}
}
