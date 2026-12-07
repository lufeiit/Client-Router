// Package device exposes non-secret router metadata for panel device binding
// and LFExp outbound configuration assembly.
package device

import (
	"os"
	"runtime"
	"strings"
)

// Info describes the local router without exposing its hardware identifier.
// The stable identifier is held by state.RouterState and passed separately.
type Info struct {
	Name      string
	OS        string
	OSVersion string
	Model     string
}

// Local returns a best-effort description that is safe to report to the panel.
func Local() Info {
	hostname, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostname) == "" {
		hostname = "Router"
	}
	return Info{
		Name:      strings.TrimSpace(hostname),
		OS:        "Linux",
		OSVersion: runtime.GOOS + " (" + runtime.GOARCH + ")",
		Model:     "router",
	}
}
