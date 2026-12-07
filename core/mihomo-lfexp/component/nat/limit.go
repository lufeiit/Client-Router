package nat

import (
	"container/list"
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/xsync"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
)

// 容量契约（Capacity Contract）
//
// 设计前提：路由器必须能管住下面的设备。局域网里的设备千奇百怪，单个设备完全可能
// 在几分钟内建立上万条 UDP 会话（P2P / 下载器 / 异常客户端）把 NAT 表和内存拖爆
// —— 实测：内网单设备 20709 条会话，内核 RSS 冲到 4.5GB、fd 22012。
//
// 这里给出两条硬边界：
//
//   - 单源 IP 配额：任何一台设备最多同时占用 MaxSessionsPerHost 条会话，超出只拒绝
//     **它自己**的新会话，同网段其他设备完全不受影响；
//   - 全局上限：所有设备合计不超过 MaxSessions 条；达到上限时**回收最旧的会话**，
//     而不是拒绝新设备 —— "拒绝新设备"正是 conntrack 打满时全网假死的失败模式，
//     必须避免。
//
// 配置：环境变量 NAT_MAX_SESSIONS / NAT_MAX_SESSIONS_PER_HOST，或配置文件
// `nat-limits:` 段（见 config.RawNatLimits）。取值 0 表示不覆盖（用默认/环境变量），
// 负值表示不限制（仅供调试）。
const (
	DefaultMaxSessions        = 8192
	DefaultMaxSessionsPerHost = 2048
)

// 全局超限时回收到低水位，避免每建一条会话就触发一次回收
const (
	recycleHighWater = 100
	recycleLowWater  = 90
)

// 单源计数表的硬上限（LAN 客户端数量级）：防止伪造源 IP 撑爆内存，
// 超过后新来源只受全局上限约束。
const maxTrackedHosts = 1 << 16

// 拒绝/回收日志的聚合间隔（避免刷屏）
const guardLogInterval = 30 * time.Second

var (
	// ErrHostSessionLimit 单台设备的会话数达到配额
	ErrHostSessionLimit = errors.New("nat: 该设备会话数达到上限")
	// ErrGlobalSessionLimit 全局会话数达到上限且无可回收会话
	ErrGlobalSessionLimit = errors.New("nat: 全局会话数达到上限")
)

// 容量契约是进程级策略：配置热更新后对所有已存在的 Table 立即生效。
//
// 两个来源，优先级：
//  1. 显式（配置文件 / 环境变量）—— 人为决策，永远优先；
//  2. 自动（component/memguard 按设备实际空闲内存推导）—— 默认走这条，
//     因为正式版安装的设备千奇百怪，写死的数字换一台就不对。
var (
	explicitMaxTotal   atomic.Int64
	explicitMaxPerHost atomic.Int64
	autoMaxTotal       atomic.Int64
	autoMaxPerHost     atomic.Int64

	tablesMu sync.Mutex
	tables   []*Table
)

func init() {
	if v, ok := envLimitValue("NAT_MAX_SESSIONS"); ok {
		explicitMaxTotal.Store(int64(v))
	}
	if v, ok := envLimitValue("NAT_MAX_SESSIONS_PER_HOST"); ok {
		explicitMaxPerHost.Store(int64(v))
	}
}

// SetLimits 显式配额（配置文件 / 环境变量），覆盖自动推导值。
// <=0 表示不限制（负值）或未设置（0 —— 此时回退到自动推导/默认值）。
// 本地 socket 容量契约（Local Conn Capacity Contract）
//
// 背景：客户端访问的每个 peer 都会在内核里占一条本地 UDP socket（1 个读协程 +
// pool.UDPBufferSize 缓冲），而这些 socket 挂在 entry.LocalUDPConnMap 上、**不随
// 会话数变化**，所以上面的单设备会话配额管不到它们。实测：内网一台 P2P 设备 8.7
// 小时把内核 socket 堆到 6982 个、RSS 363MB、fd 4653，MemAvailable 掉到 41MB，
// 表现为该路由下设备首次访问超时、刷新才恢复。
//
// 与上面的会话配额同一条原则：超限时**回收最旧的** socket，而不是拒绝新流量。
// listener/tproxy 的读协程在 net.ErrClosed 时会自行退出并归还缓冲，所以这里只需
// Close。
//
// 配置优先级（与上面的会话配额一致）：环境变量 NAT_MAX_LOCAL_CONNS_PER_SESSION /
// NAT_MAX_LOCAL_CONNS_GLOBAL > memguard 按设备实际空闲内存推导 > 内置默认。
// 0 = 未设置（回退），负值 = 不限制（调试用）。
const (
	DefaultMaxLocalConnsPerSession = 256
	DefaultMaxLocalConnsGlobal     = 1024
)

var (
	explicitLocalPerSession atomic.Int64
	explicitLocalGlobal     atomic.Int64
	autoLocalPerSession     atomic.Int64
	autoLocalGlobal         atomic.Int64

	// localConns 当前存活的本地 socket 数；只在新增/回收时增减，用作快速判断。
	localConns atomic.Int64
	// recycledLocalConns 累计回收数。
	recycledLocalConns atomic.Int64
	localConnLogStamp  atomic.Int64
)

func init() {
	if value, ok := envLimitValue("NAT_MAX_LOCAL_CONNS_PER_SESSION"); ok {
		explicitLocalPerSession.Store(int64(value))
	}
	if value, ok := envLimitValue("NAT_MAX_LOCAL_CONNS_GLOBAL"); ok {
		explicitLocalGlobal.Store(int64(value))
	}
}

// SetLocalConnLimits 显式配额（环境变量/测试），覆盖自动推导值。
// 0 = 未设置（回退到推导值/默认），负值 = 不限制。
func SetLocalConnLimits(perSession, global int) {
	explicitLocalPerSession.Store(int64(perSession))
	explicitLocalGlobal.Store(int64(global))
}

// SetAutoLocalConnLimits 由内存治理（component/memguard）按设备实际空闲内存下发。
// 显式配置存在时会被忽略（不让自动推导覆盖人为决策）。
func SetAutoLocalConnLimits(perSession, global int) {
	autoLocalPerSession.Store(int64(perSession))
	autoLocalGlobal.Store(int64(global))
}

// LocalConnLimits 返回生效中的配额。
func LocalConnLimits() (perSession, global int) {
	return int(effectiveLocalPerSession()), int(effectiveLocalGlobal())
}

func effectiveLocalPerSession() int64 {
	if value := explicitLocalPerSession.Load(); value != 0 {
		return value
	}
	if value := autoLocalPerSession.Load(); value > 0 {
		return value
	}
	return DefaultMaxLocalConnsPerSession
}

func effectiveLocalGlobal() int64 {
	if value := explicitLocalGlobal.Load(); value != 0 {
		return value
	}
	if value := autoLocalGlobal.Load(); value > 0 {
		return value
	}
	return DefaultMaxLocalConnsGlobal
}

// LocalConnStats 本地 socket 配额的运行时快照。
func LocalConnStats() (live, perSession, global, recycled int64) {
	return localConns.Load(), effectiveLocalPerSession(), effectiveLocalGlobal(), recycledLocalConns.Load()
}

// reportLocalConnRecycle 聚合上报回收事件（与 guardLogInterval 同节奏），
// 避免洪泛时刷屏；洪泛本身在 249 上实测过一个多小时，日志不能成为新问题。
func reportLocalConnRecycle() {
	recycledLocalConns.Add(1)
	now := time.Now().UnixNano()
	last := localConnLogStamp.Load()
	if last != 0 && now-last < int64(guardLogInterval) {
		return
	}
	if !localConnLogStamp.CompareAndSwap(last, now) {
		return
	}
	perSession, global := LocalConnLimits()
	log.Warnln("nat: 回收最旧的本地 UDP socket（单设备 %d / 全局 %d，存活 %d，累计回收 %d）", perSession, global, localConns.Load(), recycledLocalConns.Load())
}

func SetLimits(maxTotal, maxPerHost int) {
	explicitMaxTotal.Store(int64(maxTotal))
	explicitMaxPerHost.Store(int64(maxPerHost))
}

// SetAutoLimits 由内存治理（component/memguard）按设备实际空闲内存下发。
// 显式配置存在时会被忽略（不让自动推导覆盖人为决策）。
func SetAutoLimits(maxTotal, maxPerHost int) {
	autoMaxTotal.Store(int64(maxTotal))
	autoMaxPerHost.Store(int64(maxPerHost))
}

func effectiveMaxTotal() int64 {
	if v := explicitMaxTotal.Load(); v != 0 {
		return v
	}
	if v := autoMaxTotal.Load(); v != 0 {
		return v
	}
	return DefaultMaxSessions
}

func effectiveMaxPerHost() int64 {
	if v := explicitMaxPerHost.Load(); v != 0 {
		return v
	}
	if v := autoMaxPerHost.Load(); v != 0 {
		return v
	}
	return DefaultMaxSessionsPerHost
}

// Limits 返回当前生效的容量契约（显式优先，否则自动，否则内置默认）。
func Limits() (maxTotal, maxPerHost int) {
	return int(effectiveMaxTotal()), int(effectiveMaxPerHost())
}

// EffectiveLimit 把配置值归一化：0 = 不覆盖（用 def），其余原样（负值 = 不限制）。
func EffectiveLimit(value, def int) int {
	if value == 0 {
		return def
	}
	return value
}

func envLimitValue(key string) (int, bool) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return 0, false
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		log.Warnln("[NAT] 环境变量 %s=%q 不是整数，已忽略", key, value)
		return 0, false
	}
	return n, true
}

// hostOf 从会话键（"IP:port"）取源地址；键不含端口时返回原串。
func hostOf(key string) string {
	if host, _, err := net.SplitHostPort(key); err == nil && host != "" {
		return host
	}
	return key
}

// HostSessions 单台设备的会话数
type HostSessions struct {
	Host     string
	Sessions int64
}

// Stats 容量契约的运行时快照
//
// TrackedHosts 只统计当前仍有会话的设备（计数表会保留历史源地址）。
type Stats struct {
	Total          int64 `json:"total"`
	MaxTotal       int64 `json:"max-total"`
	MaxPerHost     int64 `json:"max-per-host"`
	TrackedHosts   int   `json:"active-hosts"`
	DroppedByHost  int64 `json:"dropped-by-host"`
	DroppedByTotal int64 `json:"dropped-by-total"`
	Recycled       int64 `json:"recycled"`
	// 本地 socket 配额（见下方 Local Conn Capacity Contract）：客户端到每个 peer
	// 一条 socket，与会话数无关，必须单独统计。
	LocalConns         int64 `json:"local-conns"`
	MaxLocalConns      int64 `json:"max-local-conns"`
	MaxLocalPerSession int64 `json:"max-local-conns-per-session"`
	RecycledLocalConns int64 `json:"recycled-local-conns"`
}

type hostCounter struct {
	n atomic.Int64
}

// guard 负责计数、FIFO 顺序（近似 LRU）与限额告警，不持有 entry
type guard struct {
	total atomic.Int64
	hosts xsync.Map[string, *hostCounter]

	mu    sync.Mutex
	order *list.List
	elems map[string]*list.Element

	droppedByHost  atomic.Int64
	droppedByTotal atomic.Int64
	recycled       atomic.Int64
	hostsOverflow  atomic.Bool

	logMu   sync.Mutex
	lastLog time.Time
}

func newGuard() *guard {
	return &guard{
		order: list.New(),
		elems: make(map[string]*list.Element),
	}
}

// hostCounter 取（或建立）源地址计数；返回 false 表示计数表已满，只能按全局上限约束。
func (g *guard) hostCounter(host string) (*hostCounter, bool) {
	if c, ok := g.hosts.Load(host); ok {
		return c, true
	}
	if g.hosts.Size() >= maxTrackedHosts {
		if g.hostsOverflow.CompareAndSwap(false, true) {
			log.Warnln("[NAT] 追踪的源地址已超过 %d 个（疑似伪造源），后续新来源只受全局上限约束", maxTrackedHosts)
		}
		return nil, false
	}
	c, _ := g.hosts.LoadOrStoreFn(host, func() *hostCounter { return new(hostCounter) })
	return c, true
}

// push 记录会话创建顺序（回收时从头部取最旧的）
func (g *guard) push(key string) {
	g.mu.Lock()
	if _, ok := g.elems[key]; !ok {
		g.elems[key] = g.order.PushBack(key)
	}
	g.mu.Unlock()
}

// popOldest 摘除并返回最旧的会话键；已无会话时返回 false
func (g *guard) popOldest() (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	front := g.order.Front()
	if front == nil {
		return "", false
	}
	key, _ := front.Value.(string)
	g.order.Remove(front)
	delete(g.elems, key)
	return key, true
}

// forget 会话正常结束：减计数 + 摘除顺序记录
func (g *guard) forget(key string) {
	g.total.Add(-1)
	if c, ok := g.hosts.Load(hostOf(key)); ok && c != nil {
		c.n.Add(-1)
	}
	g.mu.Lock()
	if elem, ok := g.elems[key]; ok {
		g.order.Remove(elem)
		delete(g.elems, key)
	}
	g.mu.Unlock()
}

// activeHosts 统计当前仍有会话的设备数（计数表会保留历史来源，故需过滤）。
// 只用于周期性告警与 Stats，不在包转发路径上。
func (g *guard) activeHosts() int {
	count := 0
	g.hosts.Range(func(_ string, c *hostCounter) bool {
		if c != nil && c.n.Load() > 0 {
			count++
		}
		return true
	})
	return count
}

// report 聚合告警：同一条信息 guardLogInterval 内只打一次
func (g *guard) report(reason string, detail string) {
	g.logMu.Lock()
	if time.Since(g.lastLog) < guardLogInterval {
		g.logMu.Unlock()
		return
	}
	g.lastLog = time.Now()
	g.logMu.Unlock()

	maxTotal, maxPerHost := Limits()
	msg := fmt.Sprintf("[NAT] %s%s；当前会话 %d（全局上限 %d，单设备上限 %d，在用设备 %d）；累计：单设备拒绝 %d、全局拒绝 %d、回收 %d",
		reason, detail, g.total.Load(), maxTotal, maxPerHost, g.activeHosts(),
		g.droppedByHost.Load(), g.droppedByTotal.Load(), g.recycled.Load())
	log.Warnln("%s", msg)
}

func (g *guard) snapshot() Stats {
	maxTotal, maxPerHost := Limits()
	return Stats{
		Total:              g.total.Load(),
		MaxTotal:           int64(maxTotal),
		MaxPerHost:         int64(maxPerHost),
		TrackedHosts:       g.activeHosts(),
		DroppedByHost:      g.droppedByHost.Load(),
		DroppedByTotal:     g.droppedByTotal.Load(),
		Recycled:           g.recycled.Load(),
		LocalConns:         localConns.Load(),
		MaxLocalConns:      effectiveLocalGlobal(),
		MaxLocalPerSession: effectiveLocalPerSession(),
		RecycledLocalConns: recycledLocalConns.Load(),
	}
}

// Stats 返回容量契约的运行时快照
func (t *Table) Stats() Stats {
	return t.guard.snapshot()
}

func registerTable(t *Table) {
	tablesMu.Lock()
	tables = append(tables, t)
	tablesMu.Unlock()
}

// Snapshot 返回进程内所有 nat 表的聚合快照。
//
// 内存治理（component/memguard）用它读「当前会话数」来校准每条会话的实际开销，
// 以及读「在用设备数」来算单设备的公平份额。
func Snapshot() Stats {
	tablesMu.Lock()
	ts := make([]*Table, len(tables))
	copy(ts, tables)
	tablesMu.Unlock()

	out := Stats{}
	for _, t := range ts {
		s := t.Stats()
		out.Total += s.Total
		out.TrackedHosts += s.TrackedHosts
		out.DroppedByHost += s.DroppedByHost
		out.DroppedByTotal += s.DroppedByTotal
		out.Recycled += s.Recycled
		out.LocalConns += s.LocalConns
		out.RecycledLocalConns += s.RecycledLocalConns
	}
	out.MaxTotal = effectiveMaxTotal()
	out.MaxPerHost = effectiveMaxPerHost()
	out.MaxLocalConns = effectiveLocalGlobal()
	out.MaxLocalPerSession = effectiveLocalPerSession()
	return out
}

// TopHosts 返回会话数最多的 n 台设备（排查"哪台设备在刷"用）。n<=0 表示全部。
func (t *Table) TopHosts(n int) []HostSessions {
	var all []HostSessions
	t.guard.hosts.Range(func(host string, c *hostCounter) bool {
		if c == nil {
			return true
		}
		if count := c.n.Load(); count > 0 {
			all = append(all, HostSessions{Host: host, Sessions: count})
		}
		return true
	})
	sort.Slice(all, func(i, j int) bool {
		if all[i].Sessions != all[j].Sessions {
			return all[i].Sessions > all[j].Sessions
		}
		return all[i].Host < all[j].Host
	})
	if n > 0 && len(all) > n {
		all = all[:n]
	}
	return all
}

// create 是会话创建路径：先过容量契约，再分配资源
func (t *Table) create(key string, maker func() C.PacketSender) (C.PacketSender, bool, error) {
	host := hostOf(key)

	// 1) 单设备配额：超出只拒绝这台设备的新会话。
	//    注意先判后建，绝不调用 maker —— 超额设备的包直接丢弃，不占任何资源。
	counter, tracked := t.guard.hostCounter(host)
	if tracked {
		if max := effectiveMaxPerHost(); max > 0 && counter.n.Load() >= max {
			t.guard.droppedByHost.Add(1)
			t.guard.report("设备会话数超配额，已丢弃新会话", "（设备 "+host+"）")
			return nil, false, ErrHostSessionLimit
		}
	}

	// 2) 全局上限：满了先回收最旧的会话，保住"新设备能用"
	max := effectiveMaxTotal()
	if max > 0 && t.guard.total.Load() >= max {
		t.recycle(max)
		if t.guard.total.Load() >= max {
			t.guard.droppedByTotal.Add(1)
			t.guard.report("全局会话数超上限且无可回收会话，已丢弃新会话", "")
			return nil, false, ErrGlobalSessionLimit
		}
	}

	item, loaded := t.mapping.LoadOrStoreFn(key, func() *entry {
		return &entry{PacketSender: maker()}
	})
	if !loaded {
		if tracked {
			counter.n.Add(1)
		}
		t.guard.total.Add(1)
		t.guard.push(key)
	}
	return item.PacketSender, loaded, nil
}

// recycle 回收最旧的会话直到降到低水位（recycleLowWater%）。
// 被回收的会话立即断开，其处理协程会在读写报错后自行退出。
func (t *Table) recycle(max int64) {
	low := max * recycleLowWater / recycleHighWater
	freed := 0
	for t.guard.total.Load() >= max {
		key, ok := t.guard.popOldest()
		if !ok {
			break
		}
		item, loaded := t.mapping.LoadAndDelete(key)
		if !loaded {
			continue // 已在正常关闭流程中，计数由 Delete 负责
		}
		t.guard.forget(key)
		if item != nil {
			item.shutdown()
		}
		t.guard.recycled.Add(1)
		freed++
		if t.guard.total.Load() <= low {
			break
		}
	}
	if freed > 0 {
		t.guard.report("全局会话数超上限，已回收最旧会话", "（"+strconv.Itoa(freed)+" 条）")
	}
}
