//go:build linux

package web

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// Linux 实现：/proc + syscall.Statfs（amd64/386/arm/arm64/mips/mipsle/OpenWrt 均可用）。
func kernelRelease() string {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func uptimeSeconds() float64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	value, _ := strconv.ParseFloat(fields[0], 64)
	return value
}

// cpuModel returns the first CPU model line (x86 "model name", ARM "Hardware").
func cpuModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "model name") || strings.HasPrefix(line, "Hardware") || strings.HasPrefix(line, "model") {
			if _, value, ok := strings.Cut(line, ":"); ok {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

// loadAvg returns (1m, 5m, 15m); -1 when unavailable.
func loadAvg() (float64, float64, float64) {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return -1, -1, -1
	}
	fields := strings.Fields(string(data))
	values := make([]float64, 3)
	for i := 0; i < 3 && i < len(fields); i++ {
		values[i], _ = strconv.ParseFloat(fields[i], 64)
	}
	return values[0], values[1], values[2]
}

// diskUsage returns used/total MiB for the mount containing path.
func diskUsage(path string) (usedMB, totalMB float64, mount string) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0, path
	}
	blockSize := uint64(stat.Bsize)
	total := stat.Blocks * blockSize
	free := stat.Bavail * blockSize
	if total == 0 {
		return 0, 0, path
	}
	return float64(total-free) / 1048576, float64(total) / 1048576, path
}
