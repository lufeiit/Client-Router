package orchestrator

import (
	"testing"

	"router-lfexp/internal/firewall"
)

type typedNilNetwork struct{}

func (n *typedNilNetwork) Enable(bool, bool) error             { return nil }
func (n *typedNilNetwork) Disable() error                      { return nil }
func (n *typedNilNetwork) SetCommonPorts(string) bool          { return false }
func (n *typedNilNetwork) SetFakeIPRanges(string, string) bool { return false }

func (n *typedNilNetwork) SetClientPolicy(firewall.ClientPolicy) bool { return false }

func (n *typedNilNetwork) SetP2PUDPThreshold(int) bool { return false }

// TestNewNormalizesTypedNil ensures a typed-nil network does not crash the
// Close path (Go interfaces holding a nil pointer are non-nil).
func TestNewNormalizesTypedNil(t *testing.T) {
	var network *typedNilNetwork // nil pointer variable
	controller := New(nil, network)
	if controller.network != nil {
		t.Fatalf("network should be normalized to nil, got %#v", controller.network)
	}
	if err := controller.Close(); err != nil {
		t.Fatalf("Close with normalized nil network: %v", err)
	}
}
