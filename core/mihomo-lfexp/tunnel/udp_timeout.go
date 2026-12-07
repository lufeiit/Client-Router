package tunnel

import (
	"sync/atomic"
	"time"
)

// UDP 会话空闲超时。
//
// 默认 60s，但它是**可运行时调整**的：内存压力时由内存治理组件
// （component/memguard）临时缩短到 15s —— 缩短超时能让一批空闲会话立刻
// 超时回收，是最便宜的自救手段之一（代价只是后续请求重拨）。
//
// 因此这里必须是原子读写：热路径（UDP 每个包都会 SetReadDeadline）与治理
// goroutine 并发访问同一个值。
const defaultUDPTimeout = 60 * time.Second

var udpTimeoutNS atomic.Int64

func init() { udpTimeoutNS.Store(int64(defaultUDPTimeout)) }

// udpTimeout 当前 UDP 会话空闲超时。
func udpTimeout() time.Duration { return time.Duration(udpTimeoutNS.Load()) }

// SetUDPTimeout 运行时调整 UDP 会话空闲超时（<=0 恢复默认 60s）。
func SetUDPTimeout(d time.Duration) {
	if d <= 0 {
		d = defaultUDPTimeout
	}
	udpTimeoutNS.Store(int64(d))
}

// UDPTimeout 当前 UDP 会话空闲超时（观测/诊断用）。
func UDPTimeout() time.Duration { return udpTimeout() }
