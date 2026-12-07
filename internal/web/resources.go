package web

import (
	"net"
	"net/http"
	"os"
	"runtime"
)

// handleResources returns read-only system resources for the developer
// Resources page and the Tools → 系统信息 card. No backend state is required.
// Platform-specific readers (kernel/uptime/loadavg/cpu/disk) live in
// resources_linux.go / resources_other.go so every supported OS builds;
// non-Linux targets degrade gracefully (empty / '-' values).
func (s *Server) handleResources(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	writeJSON(writer, http.StatusOK, resourcesSnapshot())
}

func resourcesSnapshot() map[string]any {
	result := map[string]any{
		"go_os":     runtime.GOOS,
		"go_arch":   runtime.GOARCH,
		"kernel":    kernelRelease(),
		"uptime_s":  uptimeSeconds(),
		"hostname":  hostname(),
		"cpu_cores": runtime.NumCPU(),
		"cpu_model": cpuModel(),
		"ifaces":    interfacesSummary(),
	}
	if load1, load5, load15 := loadAvg(); load1 >= 0 {
		result["load1"], result["load5"], result["load15"] = load1, load5, load15
	}
	if usedMB, totalMB := systemMemMB(); totalMB > 0 {
		result["memory_used_mb"] = usedMB
		result["memory_total_mb"] = totalMB
	}
	if usedMB, totalMB, path := diskUsage("/"); totalMB > 0 {
		result["disk_used_mb"] = usedMB
		result["disk_total_mb"] = totalMB
		result["disk_path"] = path
	}
	return result
}

func hostname() string {
	value, _ := os.Hostname()
	return value
}

// interfacesSummary lists non-loopback interfaces with their IPs.
func interfacesSummary() []map[string]any {
	var result []map[string]any
	interfaces, err := net.Interfaces()
	if err != nil {
		return result
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		var ips []string
		for _, address := range addrs {
			ips = append(ips, address.String())
		}
		if len(ips) == 0 {
			continue
		}
		result = append(result, map[string]any{
			"name": iface.Name,
			"ips":  ips,
			"mac":  iface.HardwareAddr.String(),
			"up":   iface.Flags&net.FlagUp != 0,
			"mtu":  iface.MTU,
		})
	}
	return result
}
