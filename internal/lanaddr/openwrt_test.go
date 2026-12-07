package lanaddr

import "testing"

func TestParseUbusAddress(t *testing.T) {
	address := parseUbusAddress([]byte(`{"ipv4-address":[{"address":"127.0.0.1"},{"address":"192.168.8.1"}]}`))
	if address != "192.168.8.1" {
		t.Fatalf("parseUbusAddress() = %q, want 192.168.8.1", address)
	}
}

func TestAddressRejectsLoopback(t *testing.T) {
	if _, err := Address("127.0.0.1", 9090); err == nil {
		t.Fatal("Address() accepted loopback as a LAN listener")
	}
}
