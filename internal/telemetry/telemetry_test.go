package telemetry

import (
	"testing"

	"router-lfexp/internal/controller"
)

func TestSnapshotReturnsIndependentLogCopy(t *testing.T) {
	collector := &Collector{logs: []controller.Log{{Message: "safe"}}}
	first := collector.Snapshot()
	first.Logs[0].Message = "changed"
	second := collector.Snapshot()
	if second.Logs[0].Message != "safe" {
		t.Fatalf("Snapshot() leaked mutable logs: %#v", second.Logs)
	}
}
