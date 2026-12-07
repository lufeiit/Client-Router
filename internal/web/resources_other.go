//go:build !linux

package web

// 非 Linux 平台降级实现：返回空/零值，前端显示 “-”，保证跨平台编译与运行不崩溃。
func kernelRelease() string { return "" }

func uptimeSeconds() float64 { return 0 }

func cpuModel() string { return "" }

func loadAvg() (float64, float64, float64) { return -1, -1, -1 }

func diskUsage(path string) (usedMB, totalMB float64, mount string) {
	return 0, 0, path
}
