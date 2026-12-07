// Package connlimit 是 TCP 并发连接的容量契约（设备治理 L1b）。
//
// 为什么必须单独做：`component/nat` 只管 **UDP**（key = 客户端 IP:端口）。TCP 在
// mihomo 里是「一条连接 = 1 个 goroutine + 进出两条连接 + 中继缓冲」，
// **完全不经过任何表**，所以此前根本没有任何上限 —— 单台设备开几千条 TCP 连接
// 照样能把 fd 与内存拖爆（UDP 那次事故的同类问题，只是没有 UDP 那么快）。
//
// 与 nat 的策略差异（有意为之）：
//   - UDP 满：**回收最旧的会话**（丢一条 UDP 会话代价小，应用重发即可）；
//   - TCP 满：**直接拒绝新连接** —— 掐断一条正在下载/看视频的 TCP 连接，
//     用户感知是"断了"，比"新连接失败、浏览器自己重试"严重得多。
//
// 与 nat 一致的部分：单设备配额只影响该设备；先判后建（被拒绝的连接不做任何
// 资源分配）；计数 + 聚合告警；显式配置永远优先于自动推导。
package connlimit

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
)

// 内置默认（仅在自动推导与显式配置都缺失时使用）
const (
	DefaultMaxConnections        = 4096
	DefaultMaxConnectionsPerHost = 512
	// 出节点连接的默认值（无自动推导时）：比管道上限小一个量级 ——
	// 隧道并发本来就受节点带宽与 LFExp 会话容量约束。
	DefaultProxiedConnections        = 1024
	DefaultProxiedConnectionsPerHost = 256
)

// maxTrackedHosts 计数表硬上限（LAN 客户端数量级），防止伪造源 IP 撑爆内存
const maxTrackedHosts = 1 << 16

// logInterval 拒绝告警的聚合间隔
const logInterval = 30 * time.Second

var (
	// ErrHostLimit 该设备的 TCP 并发连接达到配额
	ErrHostLimit = errors.New("connlimit: 该设备 TCP 连接数达到上限")
	// ErrTotalLimit 全局 TCP 并发连接达到上限
	ErrTotalLimit = errors.New("connlimit: 全局 TCP 连接数达到上限")
	// ErrProxiedHostLimit 该设备**出节点**的 TCP 并发连接达到配额
	ErrProxiedHostLimit = errors.New("connlimit: 该设备出节点的 TCP 连接数达到上限")
	// ErrProxiedTotalLimit 全局**出节点**的 TCP 并发连接达到上限
	ErrProxiedTotalLimit = errors.New("connlimit: 全局出节点的 TCP 连接数达到上限")
)

// 容量契约：显式（配置/环境变量）优先，否则用自动推导（memguard 按设备内存下发）
var (
	explicitMaxTotal   atomic.Int64
	explicitMaxPerHost atomic.Int64
	autoMaxTotal       atomic.Int64
	autoMaxPerHost     atomic.Int64
)

// 第二维：**出节点**的连接（LFExp 隧道）。
//
// 为什么要分开：一条出节点的连接会独占一条隧道流（加密 + 收发缓冲），成本比一条
// 直连（国内网站 / 局域网）连接高一个数量级 —— 直连不过是 1 个 goroutine + 两条
// socket 的中继。两者混在一个上限里就会出现「隧道并发不高、直连并发正常，却被
// 全局上限一起拒掉」：实测（249）用户看到的正是「国内网站经常打不开」。
var (
	explicitProxiedTotal   atomic.Int64
	explicitProxiedPerHost atomic.Int64
	autoProxiedTotal       atomic.Int64
	autoProxiedPerHost     atomic.Int64
)

func init() {
	if v, ok := envLimit("TCP_MAX_CONNECTIONS"); ok {
		explicitMaxTotal.Store(int64(v))
	}
	if v, ok := envLimit("TCP_MAX_CONNECTIONS_PER_HOST"); ok {
		explicitMaxPerHost.Store(int64(v))
	}
	if v, ok := envLimit("LFEXP_TCP_MAX_CONNECTIONS"); ok {
		explicitProxiedTotal.Store(int64(v))
	}
	if v, ok := envLimit("LFEXP_TCP_MAX_CONNECTIONS_PER_HOST"); ok {
		explicitProxiedPerHost.Store(int64(v))
	}
}

// SetLimits 显式配额（配置文件 / 环境变量），覆盖自动推导值。
func SetLimits(maxTotal, maxPerHost int) {
	explicitMaxTotal.Store(int64(maxTotal))
	explicitMaxPerHost.Store(int64(maxPerHost))
}

// SetAutoLimits 由内存治理（component/memguard）按设备实际空闲内存下发。
func SetAutoLimits(maxTotal, maxPerHost int) {
	autoMaxTotal.Store(int64(maxTotal))
	autoMaxPerHost.Store(int64(maxPerHost))
}

// Limits 返回当前生效的容量契约（<=0 表示该维度不限制）。
func Limits() (maxTotal, maxPerHost int) {
	return int(effectiveMaxTotal()), int(effectiveMaxPerHost())
}

func effectiveMaxTotal() int64 {
	if v := explicitMaxTotal.Load(); v != 0 {
		return v
	}
	if v := autoMaxTotal.Load(); v != 0 {
		return v
	}
	return DefaultMaxConnections
}

func effectiveMaxPerHost() int64 {
	if v := explicitMaxPerHost.Load(); v != 0 {
		return v
	}
	if v := autoMaxPerHost.Load(); v != 0 {
		return v
	}
	return DefaultMaxConnectionsPerHost
}

// SetProxiedLimits 显式配额（环境变量），覆盖自动推导值。
func SetProxiedLimits(maxTotal, maxPerHost int) {
	explicitProxiedTotal.Store(int64(maxTotal))
	explicitProxiedPerHost.Store(int64(maxPerHost))
}

// SetAutoProxiedLimits 由内存治理（component/memguard）按设备实际空闲内存下发。
func SetAutoProxiedLimits(maxTotal, maxPerHost int) {
	autoProxiedTotal.Store(int64(maxTotal))
	autoProxiedPerHost.Store(int64(maxPerHost))
}

// ProxiedLimits 返回当前生效的「出节点连接」容量契约（<=0 表示该维度不限制）。
func ProxiedLimits() (maxTotal, maxPerHost int) {
	return int(effectiveProxiedTotal()), int(effectiveProxiedPerHost())
}

func effectiveProxiedTotal() int64 {
	if v := explicitProxiedTotal.Load(); v != 0 {
		return v
	}
	if v := autoProxiedTotal.Load(); v != 0 {
		return v
	}
	return DefaultProxiedConnections
}

func effectiveProxiedPerHost() int64 {
	if v := explicitProxiedPerHost.Load(); v != 0 {
		return v
	}
	if v := autoProxiedPerHost.Load(); v != 0 {
		return v
	}
	return DefaultProxiedConnectionsPerHost
}

func envLimit(key string) (int, bool) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return 0, false
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		log.Warnln("[CONNLIMIT] 环境变量 %s=%q 不是整数，已忽略", key, value)
		return 0, false
	}
	return n, true
}

// ── 计数器 ───────────────────────────────────────────────────────────
//
// 这里用互斥锁保护的普通 map，而不是 nat 那样的无锁结构：
// Acquire 只在**每条 TCP 连接建立时**调用一次（不是每个包），锁开销可忽略；
// 而且有锁才能安全地把归零的设备从表里摘掉（nat 的每包路径不能这么做）。
type limiter struct {
	mu    sync.Mutex
	total int
	hosts map[string]int

	refusedHost   atomic.Int64
	refusedTotal  atomic.Int64
	overflowHosts atomic.Bool

	logMu   sync.Mutex
	lastLog time.Time
}

var global = &limiter{hosts: make(map[string]int)}

// proxied 是「出节点连接」的独立计数器：直连连接不计入，见文件头说明。
var proxied = &limiter{hosts: make(map[string]int)}

// Stats 运行时快照
//
// Total/Proxied 是两维：Total 是管道安全网（含直连），Proxied 只数真正出节点的
// 连接。用户看到的「连接数」以 Total 为准，「到节点的并发」看 Proxied。
type Stats struct {
	Total         int   `json:"total"`
	MaxTotal      int64 `json:"max-total"`
	MaxPerHost    int64 `json:"max-per-host"`
	ActiveHosts   int   `json:"active-hosts"`
	RefusedHost   int64 `json:"refused-by-host"`
	RefusedTotal  int64 `json:"refused-by-total"`
	OverflowHosts bool  `json:"host-table-overflow"`

	Proxied             int   `json:"proxied"`
	MaxProxied          int64 `json:"max-proxied"`
	MaxProxiedPerHost   int64 `json:"max-proxied-per-host"`
	ProxiedHosts        int   `json:"proxied-hosts"`
	RefusedProxiedHost  int64 `json:"refused-proxied-by-host"`
	RefusedProxiedTotal int64 `json:"refused-proxied-by-total"`
}

// HostConns 单台设备的并发连接数
type HostConns struct {
	Host  string `json:"host"`
	Conns int    `json:"connections"`
}

// Snapshot 当前快照
func Snapshot() Stats {
	maxTotal, maxPerHost := Limits()
	maxProxied, maxProxiedPerHost := ProxiedLimits()
	global.mu.Lock()
	total, activeHosts := global.total, len(global.hosts)
	global.mu.Unlock()
	proxied.mu.Lock()
	proxiedTotal, proxiedHosts := proxied.total, len(proxied.hosts)
	proxied.mu.Unlock()
	return Stats{
		Total:         total,
		MaxTotal:      int64(maxTotal),
		MaxPerHost:    int64(maxPerHost),
		ActiveHosts:   activeHosts,
		RefusedHost:   global.refusedHost.Load(),
		RefusedTotal:  global.refusedTotal.Load(),
		OverflowHosts: global.overflowHosts.Load(),

		Proxied:             proxiedTotal,
		MaxProxied:          int64(maxProxied),
		MaxProxiedPerHost:   int64(maxProxiedPerHost),
		ProxiedHosts:        proxiedHosts,
		RefusedProxiedHost:  proxied.refusedHost.Load(),
		RefusedProxiedTotal: proxied.refusedTotal.Load(),
	}
}

// TopHosts 并发连接数最多的 n 台设备（排查"哪台设备在刷连接"）。
func TopHosts(n int) []HostConns {
	global.mu.Lock()
	out := make([]HostConns, 0, len(global.hosts))
	for host, count := range global.hosts {
		out = append(out, HostConns{Host: host, Conns: count})
	}
	global.mu.Unlock()

	sortHostConns(out)
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

func sortHostConns(list []HostConns) {
	// 连接数降序；相同则按 host 升序，保证输出稳定
	for i := 1; i < len(list); i++ {
		for j := i; j > 0; j-- {
			if list[j].Conns > list[j-1].Conns ||
				(list[j].Conns == list[j-1].Conns && list[j].Host < list[j-1].Host) {
				list[j], list[j-1] = list[j-1], list[j]
				continue
			}
			break
		}
	}
}

// IsNodeBoundType 报告某种出站类型是否真的要**出节点**（LFExp 隧道）。
//
// 直连（DIRECT/COMPATIBLE）与拒绝类出站（REJECT/PASS/REJECT-DROP）都不进隧道，
// 成本只是 1 个 goroutine + 两条 socket 的中继；而一条出节点的连接会独占一条
// 隧道流（加密 + 收发缓冲），贵一个数量级。调方（tunnel）用它决定要不要占用
// AcquireProxied 的名额 —— 国内网站与局域网直连因此不受「到节点」配额影响。
func IsNodeBoundType(adapterType C.AdapterType) bool {
	switch adapterType {
	case C.Direct, C.Compatible, C.Reject, C.Pass, C.RejectDrop:
		return false
	}
	return true
}

// Acquire 尝试占用一个「管道安全网」名额：**所有**入站 TCP 连接（含直连）都要
// 经过它。返回的 release 必须**恰好调用一次**（内部已做幂等保护）。错误非 nil 时
// 表示拒绝，调用方应立即关闭连接。
//
// 回环地址（内核自身、Web UI、健康检查）不参与限额，避免自锁。
func Acquire(src netip.Addr) (func(), error) {
	maxTotal, maxPerHost := Limits()
	return global.acquire(src, int64(maxTotal), int64(maxPerHost), ErrHostLimit, ErrTotalLimit, "TCP")
}

// AcquireProxied 尝试占用一个「出节点连接」名额：**只有真正要出隧道（非直连）**
// 的连接才调用它。国内网站与局域网直连不吃这个配额，否则一台设备刷国内网页就能
// 把「到节点」的并发配额耗光。见文件头「两维容量契约」。
func AcquireProxied(src netip.Addr) (func(), error) {
	maxTotal, maxPerHost := ProxiedLimits()
	return proxied.acquire(src, int64(maxTotal), int64(maxPerHost),
		ErrProxiedHostLimit, ErrProxiedTotalLimit, "出节点 TCP")
}

// acquire 是两维共用的占用逻辑：先判后建（被拒绝的连接不做任何资源分配）。
func (l *limiter) acquire(src netip.Addr, maxTotal, maxPerHost int64, hostErr, totalErr error, what string) (func(), error) {
	if maxTotal <= 0 && maxPerHost <= 0 {
		return noopRelease, nil
	}

	host := hostKey(src)
	if host == "" || src.IsLoopback() {
		return noopRelease, nil
	}

	l.mu.Lock()
	if maxPerHost > 0 && int64(l.hosts[host]) >= maxPerHost {
		l.mu.Unlock()
		l.refusedHost.Add(1)
		l.report("设备 "+what+" 连接数超配额，已拒绝新连接", "（设备 "+host+"）", maxTotal, maxPerHost)
		return nil, hostErr
	}
	if maxTotal > 0 && int64(l.total) >= maxTotal {
		l.mu.Unlock()
		l.refusedTotal.Add(1)
		l.report("全局 "+what+" 连接数超上限，已拒绝新连接", "", maxTotal, maxPerHost)
		return nil, totalErr
	}
	if _, tracked := l.hosts[host]; !tracked && len(l.hosts) >= maxTrackedHosts {
		// 计数表已满：不追踪该来源，但仍受全局上限约束（防伪造源 IP 撑爆内存）
		if l.overflowHosts.CompareAndSwap(false, true) {
			log.Warnln("[CONNLIMIT] 追踪的源地址已超过 %d 个（疑似伪造源），后续新来源只受全局上限约束", maxTrackedHosts)
		}
		l.total++
		l.mu.Unlock()
		return func() {
			l.mu.Lock()
			if l.total > 0 {
				l.total--
			}
			l.mu.Unlock()
		}, nil
	}
	l.hosts[host]++
	l.total++
	l.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			if l.total > 0 {
				l.total--
			}
			if n := l.hosts[host]; n > 1 {
				l.hosts[host] = n - 1
			} else {
				delete(l.hosts, host)
			}
			l.mu.Unlock()
		})
	}, nil
}

func noopRelease() {}

func hostKey(src netip.Addr) string {
	if !src.IsValid() {
		return ""
	}
	return src.Unmap().String()
}

// report 聚合告警：同一条信息 logInterval 内只打一次（避免刷屏）
func (l *limiter) report(reason, detail string, maxTotal, maxPerHost int64) {
	l.logMu.Lock()
	if time.Since(l.lastLog) < logInterval {
		l.logMu.Unlock()
		return
	}
	l.lastLog = time.Now()
	l.logMu.Unlock()

	l.mu.Lock()
	total, hosts := l.total, len(l.hosts)
	l.mu.Unlock()

	msg := fmt.Sprintf("[CONNLIMIT] %s%s；当前连接 %d（全局上限 %d，单设备上限 %d，在用设备 %d）；累计：单设备拒绝 %d、全局拒绝 %d",
		reason, detail, total, maxTotal, maxPerHost, hosts,
		l.refusedHost.Load(), l.refusedTotal.Load())
	log.Warnln("%s", msg)
}
