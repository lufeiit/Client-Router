package memguard

import (
	"os"
	"strconv"
	"strings"
)

// Source 内存信息的来源（用于诊断"这个数字是从哪来的"）
type Source string

const (
	SourceCgroupV2 Source = "cgroup-v2"
	SourceCgroupV1 Source = "cgroup-v1"
	SourceMeminfo  Source = "meminfo"
	SourceUnknown  Source = "unknown"
)

const (
	cgroupV2MaxPath     = "/sys/fs/cgroup/memory.max"
	cgroupV2CurrentPath = "/sys/fs/cgroup/memory.current"
	cgroupV1MaxPath     = "/sys/fs/cgroup/memory/memory.limit_in_bytes"
	cgroupV1CurrentPath = "/sys/fs/cgroup/memory/memory.usage_in_bytes"
	meminfoPath         = "/proc/meminfo"
)

// unlimitedThreshold：cgroup v1 用 9223372036854771712（≈2^63）表示"不限制"，
// 小于 2^60 的才是真实限制。
const unlimitedThreshold = int64(1) << 60

// Sample 一次内存采样。
type Sample struct {
	Total  int64  // 可用上限：cgroup 限额，或物理内存
	Used   int64  // 已用
	Avail  int64  // 还能用多少
	Source Source // 数据来源
}

// Valid 采样是否可用。
func (s Sample) Valid() bool { return s.Total > 0 && s.Avail > 0 }

// Read 读取本机当前内存状况：优先容器限额（cgroup），退化到 /proc/meminfo。
//
// 为什么以此为准而不是写死常量：正式版安装的路由设备千奇百怪（64MB 的
// OpenWrt 到几 GB 的 x86 软路由），任何写死的数字在另一台设备上都是错的。
func Read() Sample {
	cg, hasCgroup := readCgroup()
	mi, hasMeminfo := readMeminfo()

	switch {
	case hasCgroup && hasMeminfo && cg.Total >= mi.Total:
		// 宿主上 cgroup 限额常常等于物理内存（甚至更大）：此时物理内存更准
		return mi
	case hasCgroup:
		return cg
	case hasMeminfo:
		return mi
	default:
		return Sample{Source: SourceUnknown}
	}
}

func readCgroup() (Sample, bool) {
	if raw, err := os.ReadFile(cgroupV2MaxPath); err == nil {
		if limit, ok := parseLimit(string(raw)); ok {
			if cur := readInt(cgroupV2CurrentPath); cur > 0 {
				return Sample{Total: limit, Used: cur, Avail: limit - cur, Source: SourceCgroupV2}, true
			}
		}
	}
	if raw, err := os.ReadFile(cgroupV1MaxPath); err == nil {
		if limit, ok := parseLimit(string(raw)); ok {
			if cur := readInt(cgroupV1CurrentPath); cur > 0 {
				return Sample{Total: limit, Used: cur, Avail: limit - cur, Source: SourceCgroupV1}, true
			}
		}
	}
	return Sample{}, false
}

func readInt(path string) int64 {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// parseLimit 解析 cgroup 内存上限："max"/空/超大值 = 不限制。
func parseLimit(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "max" {
		return 0, false
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v <= 0 || v >= unlimitedThreshold {
		return 0, false
	}
	return v, true
}

func readMeminfo() (Sample, bool) {
	data, err := os.ReadFile(meminfoPath)
	if err != nil {
		return Sample{}, false
	}
	text := string(data)
	total, ok := meminfoBytes(text, "MemTotal")
	if !ok || total <= 0 {
		return Sample{}, false
	}
	// MemAvailable 是内核估算的"还能用"（含可回收的 page cache），比 MemFree 准；
	// 老内核没有该字段时退化成 MemFree + Buffers + Cached。
	avail, ok := meminfoBytes(text, "MemAvailable")
	if !ok {
		free, _ := meminfoBytes(text, "MemFree")
		buffers, _ := meminfoBytes(text, "Buffers")
		cached, _ := meminfoBytes(text, "Cached")
		avail = free + buffers + cached
	}
	if avail <= 0 {
		return Sample{}, false
	}
	if avail > total {
		avail = total
	}
	return Sample{Total: total, Used: total - avail, Avail: avail, Source: SourceMeminfo}, true
}

// meminfoBytes 取 /proc/meminfo 某一项的字节数（文件单位是 kB）。
func meminfoBytes(data, key string) (int64, bool) {
	for _, line := range strings.Split(data, "\n") {
		rest, ok := strings.CutPrefix(line, key+":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		v, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			return 0, false
		}
		return v * 1024, true
	}
	return 0, false
}
