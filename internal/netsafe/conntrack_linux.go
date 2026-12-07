//go:build linux

package netsafe

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ti-mo/conntrack"
)

const procNF = "/proc/sys/net/netfilter/"

// readCounters 读取当前占用与上限（conntrack 未启用时返回错误）。
func readCounters() (count, max int, err error) {
	count, err = readInt(procNF + "nf_conntrack_count")
	if err != nil {
		return 0, 0, err
	}
	max, err = readInt(procNF + "nf_conntrack_max")
	if err != nil {
		return 0, 0, err
	}
	return count, max, nil
}

func readInt(path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(b)))
}

// memoryTotalBytes 读 /proc/meminfo 的 MemTotal（字节）；读不到返回 0（调用方
// 会退回保守的默认值）。用于按内存推导 conntrack 扩容上限。
func memoryTotalBytes() int64 {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || kb <= 0 {
			return 0
		}
		return kb * 1024
	}
	return 0
}

// setLimit 提升 nf_conntrack_max。
func setLimit(n int) error {
	return os.WriteFile(procNF+"nf_conntrack_max", []byte(strconv.Itoa(n)), 0o644)
}

// shortenTimeouts 把默认偏长的老化时间调短，让失效连接更快回收。
// 全部为幂等写；单项失败不影响其它项。
func shortenTimeouts() {
	writeProc("nf_conntrack_tcp_timeout_established", "3600")
	writeProc("nf_conntrack_tcp_timeout_time_wait", "30")
	writeProc("nf_conntrack_tcp_timeout_close_wait", "30")
	writeProc("nf_conntrack_tcp_timeout_fin_wait", "30")
	writeProc("nf_conntrack_udp_timeout", "30")
	writeProc("nf_conntrack_udp_timeout_stream", "60")
}

func writeProc(name, val string) {
	_ = os.WriteFile(procNF+name, []byte(val), 0o644)
}

// flush 通过 netlink 清空 conntrack 表（不依赖 conntrack-tools）。
func flush() error {
	conn, err := conntrack.Dial(nil)
	if err != nil {
		return fmt.Errorf("netlink dial: %w", err)
	}
	defer conn.Close()
	if err := conn.Flush(); err != nil {
		return fmt.Errorf("flush: %w", err)
	}
	return nil
}
