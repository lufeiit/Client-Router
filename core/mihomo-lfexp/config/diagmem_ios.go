//go:build ios

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// iosDiagMem 仅 iOS：把各解析阶段内存快照追加到 App Group 容器根 extDiag.txt
// （主 App 经 VpnBridge.readExtLog 可读），用于定位 50MB jetsam 击杀点。
func iosDiagMem(tag string) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	home := C.Path.HomeDir()
	path := filepath.Join(filepath.Dir(home), "extDiag.txt")
	line := fmt.Sprintf("%s [mem-cfg] %s heap=%dKB sys=%dKB totalAlloc=%dKB\n",
		time.Now().Format("2006-01-02 15:04:05"), tag, m.HeapAlloc/1024, m.Sys/1024, m.TotalAlloc/1024)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}
