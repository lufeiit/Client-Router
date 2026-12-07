// Package memguard 是内核的内存治理组件：读设备**实际**的空闲内存，推导内核
// 可以占用的预算，并把它翻译成「会话配额」「Go 运行时软上限」下发，同时在内存
// 变紧时执行自救。
//
// 为什么必须"现场推导"而不是写死常量：正式版安装的路由设备千奇百怪（64MB 的
// OpenWrt、256MB 的随身路由、几 GB 的 x86 软路由），在一台设备上合适的数字，
// 到另一台上不是太保守就是会把它拖死。所以这里的输入只有一个 —— **这台设备
// 现在有多少可用内存**，其余全部由它推导。
//
// 每次会话的真实开销也**不写死**：用 HeapInuse 与活跃会话数的增量比**自校准**
// （不同构建的 UDPBufferSize 是 8KB/16KB，不同平台的会话成本差一个数量级）。
package memguard

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/connlimit"
	"github.com/metacubex/mihomo/component/nat"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/transport/lfexp/session"
)

const (
	// DefaultRatio 取"可用内存"的比例：路由器内核是主要消费者，但必须给系统、
	// 内核网络栈、其他进程留够。
	DefaultRatio = 1.0 / 3.0
	// DefaultMaxBudget 「自动推导」的封顶值，与面板可设的「内核内存天花板」上限
	// （32~1024MB）对齐：内存再大也不会无节制地吃。
	// 注意它只是封顶，不是实际预算 —— 实际预算还受「当前可用内存 × 1/3」限制
	// （如 1.5GB 可用 → ~500MiB，达不到 1024）。
	DefaultMaxBudget = 1024 << 20
	// DefaultMinBudget 地板：小设备也至少按这个预算运行
	DefaultMinBudget = 32 << 20
	// absoluteMinBudget 绝对底线：再紧也要给 Go 运行时留的生存空间
	// （明显低于此值会让 GC 打转，反而拖死设备）
	absoluteMinBudget = 16 << 20
	// 安全网：承诺的预算绝不超过"可用内存"的这个比例。
	// 否则地板会在极小内存设备上反噬。
	availShareCapPercent = 60
	// heapFloorMaxAvailPercent 是"把软上限抬到自身在用堆 1.5 倍"时的上限：
	// 不高于可用内存的这个比例，避免在极小内存设备上把软上限抬到不可达的高度。
	heapFloorMaxAvailPercent = 80
	// reserveMin/Max 预留给系统的内存区间（按总内存 5% 取，钳在此区间）
	reserveMinPercent = 5
	reserveMin        = 16 << 20
	reserveMax        = 64 << 20
)

// 采样间隔：正常时低频省 CPU，压力上升时自动加密（iOS 阈值状态机的做法）
const (
	normalInterval   = 30 * time.Second
	tightInterval    = 10 * time.Second
	criticalInterval = 2 * time.Second
	// 自救动作（丢空闲会话 / FreeOSMemory）的最小间隔，避免抖动
	reliefMinGap = 30 * time.Second
)

// 会话开销：默认值只是**首次校准前的兜底**，之后由实测增量比替换
const (
	defaultPerSession = 12 << 10
	minPerSession     = 4 << 10
	// maxPerSession 上限很关键：校准只用于**修正**，不能让噪声把配额算爆
	// （实测踩过：把启动期的堆增长当会话开销，算出 177KiB/条 → 全局限额
	// 只剩 277 条，稍一用 UDP 就会开始回收抖动）
	maxPerSession = 48 << 10
	// natSharePercent 会话预算占 Go 软上限的比例（各层各自封顶，
	// 真正的硬屏障是 Go 软上限 + 内存闸门）
	natSharePercent = 60

	// 地板：局域网网关至少要能同时容纳几千条 UDP 会话，
	// 256 条这种量级会把正常设备的 UDP 直接断掉
	minNatSessions = 2048
	maxNatSessions = 65536
	minPerHost     = 1024
	// 单设备配额 = 全局 / max(活跃设备数, 该值)
	hostShareDivisor = 4

	// lfexp 隧道会话比 UDP nat 会话贵（TCP 连接 + 收发缓冲 + 栈）
	lfexpSharePercent  = 50
	lfexpPerSessionEst = 64 << 10
	minLfexpLive       = 64
	// 上限只是防抱负值：天花板调大时（用户在 Web 上选高水平）隧道侧要跟着
	// 放大，否则 4096 一撞顶就不再联动
	maxLfexpLive = 32768
	minLfexpIdle = 16
	maxLfexpIdle = 1024
	// idlePerPool 是「每个节点池期望保留的空闲会话数」，见 deriveIdleBudget。
	idlePerPool = 2

	minStreams = 64
	// 同理：流上限要能随 live 放大（maxLive×2，见 deriveQuotas）
	maxStreams = 16384

	// 每会话最大共享流数（一会话多流）。上限卡在 4 是刻意的：会话数随它线性
	// 下降，但队头阻塞风险同步上升（同会话的流共用写锁与 TCP 发送缓冲），
	// 而路由是整网出口 —— 「邻居的大上传卡住我的下载」比单机场景严重得多。
	maxShareLimit = 4

	// TCP 并发连接（L1b）：Nat 表只管 UDP，TCP 不经过任何表，必须单独封顶。
	// 每条 TCP 连接比一条 UDP 会话贵得多（进出两条连接 + goroutine + 中继缓冲）。
	tcpSharePercent = 50
	tcpPerConnEst   = 32 << 10
	// 地板必须能装下一个家庭局域网：一台设备几十上百条 TCP 连接很常见，几台
	// 设备同时看视频/开网页就能到 2000+。旧地板 512 的效果是"拒绝新连接" ——
	// 实测（249）6 小时拒了 64 次，用户看到的是"国内网站经常打不开"。
	minTCPConns         = 2048
	maxTCPConns         = 32768
	minTCPPerHost       = 512
	tcpHostShareDivisor = 2

	// 出节点的连接（LFExp 隧道）单独一维：每条独占一条隧道流（加密 + 收发缓冲
	// ≈ 64KiB），比一条直连连接贵一个数量级 —— 直连只是 1 个 goroutine + 两条
	// socket 的中继。这一维才是真正吃内存的部分，由它单独封顶；国内/局域网直连
	// 不吃这个配额，否则刷国内网页就能把"到节点"的并发耗光。
	proxiedSharePercent     = 60
	proxiedPerConnEst       = 64 << 10
	minProxiedConns         = 512
	maxProxiedConns         = 16384
	minProxiedPerHost       = 128
	proxiedHostShareDivisor = 2

	// 本地 UDP socket（客户端→peer，p2p 会开出成千上万条）：单条 = 16KiB 读缓冲
	// （pool.UDPBufferSize）+ 读协程与结构体 ≈ 20KiB。按预算推导而不是写死数字，
	// 这样「内存天花板」调大时它跟着涨，小内存设备也不会被大数字压垮。
	localConnSharePercent = 12
	localSocketEst        = 20 << 10
	minLocalConns         = 128
	maxLocalConns         = 8192
	minLocalPerSession    = 16
	localHostShareDivisor = 2

	// 压力时缩短 UDP 会话空闲超时：能立刻回收一批空闲会话，代价只是后续重拨
	normalUDPTimeout = 60 * time.Second
	reliefUDPTimeout = 15 * time.Second

	// 自校准有效样本的最小增量（会话数），太小会被噪声淹没
	calibrationMinDelta = 8
)

// envMemCeilingMB 用户在 Web 上选的「内核堆上限」（MiB），由 lfrouterd 下发。
// 它代表用户明确表示"这台设备扛得住"，因此用它**抬高**天花板（见 effectiveOptions）。
const envMemCeilingMB = "LFEXP_CORE_MEM_CEILING"

// envMemLimitAuto 由 lfrouterd 在内核**未**配置显式上限时下发：表示当前 GOMEMLIMIT
// 只是保守起始值，允许本模块按设备当前可用内存把它抬到预算值。内存紧张时预算下降，
// 同样会自动往下压，所以它是双向的动态软上限。
const envMemLimitAuto = "LFEXP_CORE_GOMEMLIMIT_AUTO"

// allowRaiseRuntimeLimit 报告是否允许把 Go 运行时软上限抬到本轮预算。
// 只认白名单（1/true/yes/on），其余一律按「显式硬顶」处理 —— 语义上这是放宽
// 约束，失败必须保守。
func allowRaiseRuntimeLimit() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envMemLimitAuto))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// pickGoLimit 选择本轮的 Go 软上限：
//   - allowRaise=false：现值（运维/安装脚本显式设的）更保守时保持不抬高；
//   - allowRaise=true ：直接用预算（比现值高就抬上去，比现值低自然压低）。
//
// 抽成纯函数是为了能直接测：这条规则决定「升内存后配额会不会自动变大」。
func pickGoLimit(budget, current int64, allowRaise bool) int64 {
	if allowRaise {
		return budget
	}
	if current > 0 && current < budget {
		return current
	}
	return budget
}

func envInt64(key string) int64 {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return 0
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// Level 内存压力档位。
type Level string

const (
	LevelNormal   Level = "normal"
	LevelTight    Level = "tight"
	LevelCritical Level = "critical"
)

// Options 内存治理参数。零值即"关闭"。配置来自内核 config.yaml 的 nat-limits 段。
type Options struct {
	Enabled   bool
	Ratio     float64 // <=0 用 DefaultRatio
	MaxBudget int64   // <=0 用 DefaultMaxBudget
	MinBudget int64   // <=0 用 DefaultMinBudget
}

// Stats 内存治理的运行时快照（供 /nat 等观测接口）。
type Stats struct {
	Enabled    bool   `json:"enabled"`
	Level      string `json:"level"`
	Source     string `json:"memory-source"`
	Total      int64  `json:"mem-total"`
	Avail      int64  `json:"mem-avail"`
	Budget     int64  `json:"go-budget"`
	GoMemLimit int64  `json:"go-mem-limit"`
	HeapInuse  int64  `json:"heap-inuse"`
	HeapSys    int64  `json:"heap-sys"`
	Goroutines int    `json:"goroutines"`
	Sessions   int64  `json:"sessions"`

	PerSession    int64 `json:"per-session-bytes"`
	Calibrated    bool  `json:"calibrated"`
	Calibrations  int64 `json:"calibration-samples"`
	MaxSessions   int64 `json:"max-sessions"`
	MaxPerHost    int64 `json:"max-per-host"`
	LfexpMaxLive  int64 `json:"lfexp-max-live"`
	LfexpMaxIdle  int64 `json:"lfexp-max-idle"`
	LfexpMaxStrm  int64 `json:"lfexp-max-streams"`
	LfexpLive     int64 `json:"lfexp-live"`
	LfexpIdle     int64 `json:"lfexp-idle"`
	TCPTotal      int64 `json:"tcp-total"`
	TCPMaxTotal   int64 `json:"tcp-max-total"`
	TCPMaxPerHost int64 `json:"tcp-max-per-host"`
	// 出节点的连接：只有真正要出隧道的连接才吃这个配额，国内/局域网直连不吃。
	ProxiedTotal      int64  `json:"proxied-total"`
	ProxiedMaxTotal   int64  `json:"proxied-max-total"`
	ProxiedMaxPerHost int64  `json:"proxied-max-per-host"`
	DroppedIdle       int64  `json:"dropped-idle"`
	ReliefCount       int64  `json:"relief-count"`
	UDPTimeoutSec     int64  `json:"udp-timeout-seconds"`
	Decision          string `json:"last-decision"`
}

type governor struct {
	opts Options

	mu         sync.Mutex
	budget     int64
	level      Level
	lastRelief time.Time
	decision   string

	calib calibration

	droppedIdle atomic.Int64
	reliefCount atomic.Int64
	lastTickNS  atomic.Int64
	udpTimeoutS atomic.Int64
	// lastHeapInuse 是上一轮采样到的**自身**堆用量：算预算时用它兜底（软上限
	// 不得低于在用堆）。用缓存而不是每轮再读一次 memstats —— 读一次就是一次 STW。
	lastHeapInuse atomic.Int64
	// lastShareLimit 上次下发的共享额度。只在**推导值变化时**才下发，否则每
	// 30s 一轮的 apply 会把运维通过 /mem/share-limit 做的热调盖回去（热开关
	// 就失效了）。零值 0 与任何合法推导值（deriveShareLimit 恒返回 1..4）
	// 都不同，所以首次 apply 必然会下发一次。
	lastShareLimit atomic.Int64

	// 决策日志去重（值变了或超过间隔才打）
	logMu      sync.Mutex
	lastLine   string
	lastReport time.Time
}

// UDP 超时 setter 是包级而不是挂在 governor 上：装配层（config 包）可能在
// Start 之前或配置热重载时设置它，不能因为顺序而丢。
var (
	udpSetterMu sync.RWMutex
	udpSetter   func(time.Duration)
)

func currentUDPTimeoutSetter() func(time.Duration) {
	udpSetterMu.RLock()
	defer udpSetterMu.RUnlock()
	return udpSetter
}

var (
	govMu   sync.Mutex
	gov     *governor
	started bool
)

// Start 启动内存治理（幂等；重复调用只更新参数，不重启 goroutine）。
//
// Enabled=false 时不做任何干预（不设 Go 软上限、不下发配额），但已启动的
// goroutine 会停止下发（保持上一次的值，避免"关掉治理反而更危险"）。
func Start(opts Options) {
	govMu.Lock()
	defer govMu.Unlock()

	if !opts.Enabled {
		if gov != nil {
			gov.setOptions(opts)
		}
		return
	}
	opts.normalize()
	if gov != nil {
		gov.setOptions(opts)
		return
	}
	gov = &governor{opts: opts, level: LevelNormal}
	started = true
	// 注册内存闸门：lfexp 建会话前问"距红线还有多少余量"。
	// 设计上闸门是**事件驱动**的（每次建会话都问一次实时值），
	// 不依赖下面这条低频采样 goroutine，所以压力信号永远是新鲜的。
	session.RegisterMemoryGuard(guardProbe)
	go gov.run()
	log.Infoln("[MEMGUARD] 内存治理已启动（可用内存 × %.0f%%，预算区间 %d~%d MiB）",
		opts.Ratio*100, opts.MinBudget>>20, opts.MaxBudget>>20)
}

func (o *Options) normalize() {
	if o.Ratio <= 0 {
		o.Ratio = DefaultRatio
	}
	if o.Ratio > 1 {
		o.Ratio = 1
	}
	if o.MaxBudget <= 0 {
		o.MaxBudget = DefaultMaxBudget
	}
	if o.MinBudget <= 0 {
		o.MinBudget = DefaultMinBudget
	}
	if o.MinBudget > o.MaxBudget {
		o.MaxBudget = o.MinBudget
	}
}

func (g *governor) setOptions(opts Options) {
	opts.normalize()
	g.mu.Lock()
	g.opts = opts
	g.mu.Unlock()
}

func (g *governor) options() Options {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.opts
}

// SetUDPTimeoutSetter 注册 UDP 会话空闲超时的调整入口。
// 由装配层注入（config 包），避免 memguard 直接依赖 tunnel 造成循环引用。
func SetUDPTimeoutSetter(fn func(time.Duration)) {
	udpSetterMu.Lock()
	udpSetter = fn
	udpSetterMu.Unlock()
}

// guardProbe 提供给 lfexp 会话池的内存闸门：返回（可用 KB, 距红线余量 KB, 是否有效）。
//
// "余量" = 可用内存 − 预留线。预留线是替系统保住的那部分内存（见 reserveFor）；
// 连预留线都吃掉了，就不该再新建隧道会话了 —— 宁可个别连接失败重试，
// 也不能把整机拖到 OOM（代价是整条隧道消失 + 全量重连）。
//
// 每次调用都读实时值（建会话不是高频路径），所以闸门不依赖采样周期。
func guardProbe() (int64, int64, bool) {
	s := Read()
	if !s.Valid() {
		return 0, 0, false
	}
	reserve := reserveFor(s.Total)
	return s.Avail / 1024, (s.Avail - reserve) / 1024, true
}

// reserveFor 预留给系统的内存：总内存的 5%，钳在 [16MiB, 64MiB]。
func reserveFor(total int64) int64 {
	r := total * reserveMinPercent / 100
	if r < reserveMin {
		r = reserveMin
	}
	if r > reserveMax {
		r = reserveMax
	}
	return r
}

// classify 判定压力档位：以"可用内存相对预留线的倍数"为判据，而非绝对 MB
// —— 这样 64MB 的设备和 4GB 的设备用同一套规则。
//
// **预留线只是硬安全网，不是调优目标**：路由器上总会有别的服务、tmpfs、页缓存
// 占着内存，一台 1GB 的机器常年只剩 ~100MB（约 10%）。旧判据（低于预留线×2 即
// tight）在 249 上让它**永远**处于 tight：每轮丢一批空闲隧道会话、UDP 空闲超时
// 压到 15s、TCP 全局上限压到 512 —— 实测 6 小时拒绝新连接 64 次，用户看到的正是
// "国内网站经常打不开"。真正该降档的信号是"整机快没了"（低于预留线），
// 而不是"整机不算宽容"。
func classify(s Sample) Level {
	if !s.Valid() {
		return LevelNormal
	}
	reserve := reserveFor(s.Total)
	switch {
	case s.Avail < reserve/2:
		return LevelCritical
	case s.Avail < reserve:
		return LevelTight
	default:
		return LevelNormal
	}
}

func (g *governor) run() {
	g.tick(true)
	for {
		time.Sleep(g.interval())
		g.tick(false)
	}
}

func (g *governor) interval() time.Duration {
	g.mu.Lock()
	level := g.level
	g.mu.Unlock()
	switch level {
	case LevelCritical:
		return criticalInterval
	case LevelTight:
		return tightInterval
	default:
		return normalInterval
	}
}

// tick 一次治理决策：采样 → 算预算 → 定档位 → 下发。
func (g *governor) tick(initial bool) {
	opts := g.options()
	if !opts.Enabled {
		return
	}
	sample := Read()
	if !sample.Valid() {
		g.setDecision("内存信息不可用（cgroup/meminfo 都读不到），本次不下发")
		return
	}

	budget := g.computeBudget(sample, g.effectiveOptions(opts))
	level := classify(sample)

	g.mu.Lock()
	g.budget = g.rateLimit(budget, initial)
	budget = g.budget
	g.level = level
	g.mu.Unlock()

	g.apply(budget, level, sample)
	g.lastTickNS.Store(time.Now().UnixNano())
}

// computeBudget 把"可用内存"翻译成"内核可用的 Go 堆预算"。
//
// 级联：比例 → 天花板/地板 → 安全网（不超过可用内存的 60%）→ 绝对底线。
// 最后一步的存在是为了让地板在极小内存设备上不反噬。
func (g *governor) computeBudget(s Sample, opts Options) int64 {
	budget := int64(float64(s.Avail) * opts.Ratio)
	if budget < opts.MinBudget {
		budget = opts.MinBudget
	}
	// 软上限不得低于**自身在用堆**：实测（249）go-mem-limit 32MB 而 heap-inuse
	// 58MB，Go 于是常态化 GC + 归还内存 —— CPU 抖动（load 长期 1.3+）、内存却
	// 没省下来。抬到在用的 1.5 倍，但不超过可用内存的 80%（极小内存设备上不自噬）。
	if inuse := g.lastHeapInuse.Load(); inuse > 0 {
		floor := inuse + inuse/2
		if ceiling := s.Avail * heapFloorMaxAvailPercent / 100; floor > ceiling {
			floor = ceiling
		}
		if budget < floor {
			budget = floor
		}
	}
	if budget > opts.MaxBudget {
		budget = opts.MaxBudget
	}
	if cap := s.Avail * availShareCapPercent / 100; budget > cap {
		budget = cap
	}
	if budget < absoluteMinBudget {
		budget = absoluteMinBudget
	}
	return budget
}

// rateLimit 收紧立即生效、放宽限速（每轮最多 +10%）。
// 否则"用量上升 → 可用下降 → 预算下降"和"用量下降 → 可用上升 → 预算上升"
// 会形成振荡。
//
// ⚠ 调用方必须已持有 g.mu（sync.Mutex 不可重入）。
func (g *governor) rateLimit(target int64, initial bool) int64 {
	cur := g.budget
	if initial || cur <= 0 || target <= cur {
		return target
	}
	step := cur/10 + 1<<20
	if target > cur+step {
		return cur + step
	}
	return target
}

// apply 下发预算：Go 软上限 + 各类会话配额 + 压力自救。
func (g *governor) apply(budget int64, level Level, sample Sample) {
	memStats := readMemStats()
	natSessions := natSessionCount()
	lfexpSessions := lfexpLiveCount()
	heapInuse := int64(memStats.HeapInuse)
	g.lastHeapInuse.Store(heapInuse)

	// 只拿 **nat 增量**校准：nat 会话便宜、数量大、是设备治理的主对象；
	// lfexp 隧道会话要贵一个数量级，混在一起算会把 nat 的单条开销算爆。
	g.calib.observe(natSessions, lfexpSessions, heapInuse)
	perSession := g.calib.perSession()

	// 1) Go 运行时软上限（运行时热调，不必重启内核）。
	// 显式设的上限（面板天花板 / LFEXP_CORE_GOMEMLIMIT）绝不抬高；仅当 lfrouterd
	// 说明「当前值只是保守起始值」时，才按**当前可用内存**算出的预算抬高 ——
	// 即「可用多→预算高、可用少→自动压低」，无需人为改配置。
	// （SetMemoryLimit(-1) 只读不改；"不限制"返回 math.MaxInt64，不会小于 goLimit）
	goLimit := pickGoLimit(budget, debug.SetMemoryLimit(-1), allowRaiseRuntimeLimit())
	debug.SetMemoryLimit(goLimit)

	// 2) 会话配额：由预算×nat 占比除以**实测**单条开销得到（与实际下发的
	//    deriveQuotas 共用同一套推导）
	hosts := natActiveHosts()
	q := deriveQuotas(goLimit, level, hosts, perSession, int64(session.PoolCount()))

	nat.SetAutoLimits(int(q.NATSessions), int(q.PerHost))
	session.SetGlobalLimits(int(q.LfexpLive), int(q.LfexpIdle))
	session.SetGlobalMaxStreams(int(q.Streams))
	// 只在推导值变化时下发：否则会把 /mem/share-limit 的热调盖回去。
	if g.lastShareLimit.Swap(q.ShareLimit) != q.ShareLimit {
		session.SetSessionShareLimit(int(q.ShareLimit))
	}
	connlimit.SetAutoLimits(int(q.TCPConns), int(q.TCPPerHost))
	connlimit.SetAutoProxiedLimits(int(q.ProxiedConns), int(q.ProxiedPerHost))
	nat.SetAutoLocalConnLimits(int(q.LocalPerSession), int(q.LocalConns))

	// 3) 压力自救
	g.relieve(level, q.NATSessions, sample)

	// 4) 观测：/mem 需要控制器 token，运维日常是看 journal，
	//    所以派生值变化时（或每 5 分钟）打一行 info
	g.reportApplied(sample, q, perSession, hosts)
}

// Quotas 某一档预算下各层的配额。
//
// apply（实际下发）与 Preview（Web 上给用户看的预计值）共用 deriveQuotas，
// 保证"预览"与"实际"不会因为两套公式而漂移。
type Quotas struct {
	GoLimit     int64 `json:"go-limit"`
	NATSessions int64 `json:"nat-sessions"`
	PerHost     int64 `json:"nat-per-host"`
	LfexpLive   int64 `json:"lfexp-live"`
	LfexpIdle   int64 `json:"lfexp-idle"`
	Streams     int64 `json:"lfexp-streams"`
	// ShareLimit 每会话最大共享流数（0 = 独占）
	ShareLimit int64 `json:"lfexp-share-limit"`
	TCPConns   int64 `json:"tcp-connections"`
	TCPPerHost int64 `json:"tcp-per-host"`
	// 出节点的连接：只有真正要出隧道的连接才吃这个配额，国内/局域网直连不吃。
	ProxiedConns   int64 `json:"proxied-connections"`
	ProxiedPerHost int64 `json:"proxied-per-host"`
	// 本地 UDP socket 配额：客户端到每个 peer 一条，与会话数无关，按**单个 socket
	// 的实际开销**（16KiB 读缓冲 + 协程/结构体 ≈ 20KiB）从同一份内存预算里推。
	// 这样用户调大「内存天花板」时它会自动跟着涨，不必额外提供一个旋钮。
	LocalConns      int64 `json:"local-conns"`
	LocalPerSession int64 `json:"local-conns-per-session"`
	Level           Level `json:"level"`
	// RequestedCeiling 用户请求的天花板（0 = 自动）。仅预览时回带，
	// 用于判断"天花板是否真的被设备内存绑住了"。
	RequestedCeiling int64 `json:"requested-ceiling"`
}

// deriveQuotas 从 Go 软上限推导各层配额（纯函数，方便预览与测试）。
//
// pools 是当前已注册的 lfexp 会话池数（每节点一个），只影响空闲会话预算；
// 每次调用重新取值，因此池数变化会在下一轮 apply 里自然生效。
func deriveQuotas(goLimit int64, level Level, hosts, perSession, pools int64) Quotas {
	maxNat := clampInt64(goLimit*natSharePercent/100/perSession, minNatSessions, maxNatSessions)
	maxLive := clampInt64(goLimit*lfexpSharePercent/100/lfexpPerSessionEst, minLfexpLive, maxLfexpLive)
	maxStreams := clampInt64(maxLive*2, minStreams, maxStreams)
	// TCP 并发连接（L1b）：按同一套预算推导（UDP 的限额管不到 TCP）
	maxTCP := clampInt64(goLimit*tcpSharePercent/100/tcpPerConnEst, minTCPConns, maxTCPConns)
	// 出节点的连接（L1b 第二维）：只有真正出隧道的连接吃这个配额，直连不吃。
	maxProxied := clampInt64(goLimit*proxiedSharePercent/100/proxiedPerConnEst, minProxiedConns, maxProxiedConns)
	// 本地 socket（每个 peer 一条）：同样按预算推导，否则一台 P2P 设备就能把
	// 内核 socket/内存拉爆（实测 6982 条 / 363MB）。
	maxLocal := clampInt64(goLimit*localConnSharePercent/100/localSocketEst, minLocalConns, maxLocalConns)
	localPerSession := clampInt64(maxLocal/maxInt64(hosts, int64(localHostShareDivisor)), minLocalPerSession, maxLocalConns)

	switch level {
	case LevelCritical:
		maxNat, maxLive, maxStreams, maxTCP = maxNat/2, maxLive/2, maxStreams/2, maxTCP/2
		maxLocal, localPerSession = maxLocal/2, localPerSession/2
		maxProxied = maxProxied / 2
	case LevelTight:
		maxNat, maxLive, maxStreams, maxTCP = maxNat*3/4, maxLive*3/4, maxStreams*3/4, maxTCP*3/4
		maxLocal, localPerSession = maxLocal*3/4, localPerSession*3/4
		maxProxied = maxProxied * 3 / 4
	}

	// 单设备配额：按活跃设备数做公平份额 —— 防止"先来的设备占满，后来的
	// 一台都分不到"。至少有 hostShareDivisor 份，避免只有一台设备时过严。
	perHost := clampInt64(maxNat/maxInt64(hosts, int64(hostShareDivisor)), minPerHost, maxNat)
	tcpPerHost := clampInt64(maxTCP/maxInt64(hosts, int64(tcpHostShareDivisor)), minTCPPerHost, maxTCP)
	proxiedPerHost := clampInt64(maxProxied/maxInt64(hosts, int64(proxiedHostShareDivisor)), minProxiedPerHost, maxProxied)
	idle := deriveIdleBudget(maxLive, pools)
	shareLimit := deriveShareLimit(maxStreams, maxLive, level)

	return Quotas{
		GoLimit:         goLimit,
		NATSessions:     maxNat,
		PerHost:         perHost,
		LfexpLive:       maxLive,
		LfexpIdle:       idle,
		Streams:         maxStreams,
		ShareLimit:      shareLimit,
		TCPConns:        maxTCP,
		TCPPerHost:      tcpPerHost,
		ProxiedConns:    maxProxied,
		ProxiedPerHost:  proxiedPerHost,
		LocalConns:      maxLocal,
		LocalPerSession: localPerSession,
		Level:           level,
	}
}

// deriveShareLimit 推导「每会话最大共享流数」。
//
// 基础值直接取 maxStreams/maxLive —— 这两个量是同一个资源的两面（流总上限
// 由内存推出，每会话能装几条就是它的商），所以不会出现"两处各写一个数、
// 调了一处忘了另一处"。当前 maxStreams = maxLive×2 ⇒ 基础值恒为 2。
//
// 再叠一层压力降级：内存越紧，会话越稀缺（critical 时 maxLive 被砍半），
// 同样多的并发流用更少的会话就能装下 ⇒ 共享的边际价值更高。上限卡在 4。
func deriveShareLimit(maxStreams, maxLive int64, level Level) int64 {
	base := clampInt64(maxStreams/maxInt64(maxLive, 1), 1, maxShareLimit)
	switch level {
	case LevelTight:
		base++
	case LevelCritical:
		base *= 2
	}
	return clampInt64(base, 1, maxShareLimit)
}

// deriveIdleBudget 推导空闲会话（隧道会话池里的 idle）预算。
//
// 不能只按 maxLive 的比例算：池是**每节点一个**（订阅里多少个 lfexp 节点就有多少个
// 池；249 实测 204 个），而 maxLive/4 只跟「预算装得下多少会话」挂钩、与池数无关
// —— 512/4 = 128 个名额摊到 204 个池是平均每池 0.63 条：某个池归还第二条就会撞上
// 全局上限被直接关闭（249 实测 PUT refuse 与 GET idle empty 成对出现，30 分钟各
// 28 次 / 27 次），下次连接只能重新握手，而节点侧每次新建都会多记一笔不释放的账。
//
// 改按池数推算后，同一台设备上 refuse 降到 1 次，且只在启动瞬间发生：memguard 首轮
// apply 时池还没注册（PoolCount()==0），会退化为下界，约 30 秒后随池注册修正。
//
// 所以按「池数 × 每池保留数」推算，再夹在两侧：
//   - 下界 maxLive/4：池数很少时维持原有行为，不因这次改动反而变严；
//   - 上界 maxLive/2：空闲会话是纯缓存，可以比活跃会话给得宽，但不能多到
//     在极端情况下与活跃会话争内存。
//
// 两侧都各自夹进 [minLfexpIdle, maxLfexpIdle]：maxLive 很大时（用户在 Web 上把
// 天花板拉满）maxLive/4 会超过 maxLfexpIdle，直接拿去当下界会让 idle 突破自身上限。
func deriveIdleBudget(maxLive, pools int64) int64 {
	idle := clampInt64(pools*idlePerPool, minLfexpIdle, maxLfexpIdle)
	floor := clampInt64(maxLive/4, minLfexpIdle, maxLfexpIdle)
	if idle < floor {
		idle = floor
	}
	ceil := clampInt64(maxLive/2, minLfexpIdle, maxLfexpIdle)
	if idle > ceil {
		idle = ceil
	}
	return idle
}

// Preview 返回"若天花板取 ceilingMB（<=0 = 用当前设置）且此刻内存条件不变，
// 各层配额会是多少"。
//
// 注意：预览按"新天花板已生效"计算（即假定 GOMEMLIMIT 已随之上调），
// 而实际生效需要重启内核（GOMEMLIMIT 是启动时注入的）。
func Preview(ceilingMB int) (Quotas, Sample, error) {
	govMu.Lock()
	g := gov
	govMu.Unlock()
	if g == nil {
		return Quotas{}, Sample{}, errNotStarted
	}

	sample := Read()
	if !sample.Valid() {
		return Quotas{}, sample, errNoMemoryInfo
	}

	opts := g.options()
	if ceilingMB > 0 {
		if v := int64(ceilingMB) << 20; v > opts.MinBudget {
			opts.MaxBudget = v
		}
	} else {
		opts = g.effectiveOptions(opts)
	}

	budget := g.computeBudget(sample, opts)
	if ceilingMB <= 0 {
		// 预览"当前设置"时必须与 apply 完全一致：apply 不会抬高已配置的
		// Go 软上限（安装脚本在小内存设备上会填一个保守值）。
		if cur := debug.SetMemoryLimit(-1); cur > 0 && cur < budget {
			budget = cur
		}
	}

	quotas := deriveQuotas(budget, classify(sample), natActiveHosts(), g.calib.perSession(), int64(session.PoolCount()))
	// Requested 回带用户请求的天花板（0 = 自动），供前端判断"天花板是否真的绑定了"
	quotas.RequestedCeiling = int64(ceilingMB) << 20
	return quotas, sample, nil
}

var (
	errNotStarted   = errors.New("memguard: 内存治理未启动")
	errNoMemoryInfo = errors.New("memguard: 读不到设备内存信息")
)

// effectiveOptions 把"用户在 Web 上选的内核堆上限"折算成天花板。
//
// 两种来源语义不同，必须分开处理：
//   - 用户在 Web 上选的「内核堆上限」（LFEXP_CORE_MEM_CEILING）→ 他明确
//     表示"这台设备扛得住"，所以用它**抬高**天花板；
//   - 安装脚本在小内存设备上填的保守 GOMEMLIMIT → 只是保守默认，
//     不该被自动推导抬高，所以在 apply 里以 min 约束保留。
func (g *governor) effectiveOptions(opts Options) Options {
	if ceilingMB := envInt64(envMemCeilingMB); ceilingMB > 0 {
		if v := ceilingMB << 20; v > opts.MaxBudget {
			opts.MaxBudget = v
		}
	}
	return opts
}

// reportInterval 决策日志的最小间隔（值没变时）
const reportInterval = 5 * time.Minute

func (g *governor) reportApplied(sample Sample, q Quotas, perSession, hosts int64) {
	line := fmt.Sprintf(
		"预算 %dMiB（可用 %d/%dMiB，%s，档位 %s）；nat 全局 %d / 单设备 %d（活跃设备 %d）；隧道 live %d / idle %d / 流 %d；TCP 全局 %d / 单设备 %d；单条会话 %dB",
		q.GoLimit>>20, sample.Avail>>20, sample.Total>>20, sample.Source, q.Level,
		q.NATSessions, q.PerHost, hosts, q.LfexpLive, q.LfexpIdle, q.Streams, q.TCPConns, q.TCPPerHost, perSession)

	g.logMu.Lock()
	if line == g.lastLine && time.Since(g.lastReport) < reportInterval {
		g.logMu.Unlock()
		return
	}
	g.lastLine = line
	g.lastReport = time.Now()
	g.logMu.Unlock()

	log.Infoln("[MEMGUARD] %s", line)
}

// relieve 压力自救：先丢最不值钱的（空闲会话缓存），再缩短 UDP 超时，
// 最后才动用昂贵的手段（FreeOSMemory 会 STW）。
func (g *governor) relieve(level Level, maxNat int64, sample Sample) {
	setter := currentUDPTimeoutSetter()

	if level == LevelNormal {
		if setter != nil {
			setter(normalUDPTimeout)
			g.udpTimeoutS.Store(int64(normalUDPTimeout / time.Second))
		}
		return
	}

	now := time.Now()
	g.mu.Lock()
	allowed := now.Sub(g.lastRelief) >= reliefMinGap
	if allowed {
		g.lastRelief = now
	}
	g.mu.Unlock()
	if !allowed {
		return
	}

	// 空闲隧道会话是纯缓存：丢了只需重拨几百毫秒，优先于"拒绝新请求"
	dropped := session.DropIdleAll()
	if dropped > 0 {
		g.droppedIdle.Add(int64(dropped))
	}
	g.reliefCount.Add(1)

	if setter != nil {
		setter(reliefUDPTimeout)
		g.udpTimeoutS.Store(int64(reliefUDPTimeout / time.Second))
	}
	if level == LevelCritical {
		// 最后手段：把已归还的堆内存还给系统（会 STW，所以只在危急且限频）
		debug.FreeOSMemory()
	}

	decision := fmt.Sprintf("内存压力自救（%s）：丢弃空闲隧道会话 %d 条，UDP 空闲超时 → %s；可用内存 %d MiB / 共 %d MiB",
		level, dropped, reliefUDPTimeout, sample.Avail>>20, sample.Total>>20)
	g.setDecision(decision)
	log.Warnln("%s", decision)
}

func (g *governor) budgetValue() int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.budget
}

func (g *governor) setDecision(text string) {
	g.mu.Lock()
	g.decision = text
	g.mu.Unlock()
}

// Level 当前压力档位。
func LevelNow() Level {
	govMu.Lock()
	g := gov
	govMu.Unlock()
	if g == nil {
		return LevelNormal
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.level
}

// Snapshot 当前内存治理快照（供 /mem 等观测接口）。
func Snapshot() Stats {
	govMu.Lock()
	g := gov
	govMu.Unlock()
	if g == nil {
		return Stats{Enabled: false}
	}

	sample := Read()
	memStats := readMemStats()
	natTotal, natPerHost := nat.Limits()
	natStats := nat.Snapshot()
	live, maxLive := session.GlobalLiveStats()
	idle, maxIdle := session.GlobalIdleStats()
	_, maxStrm, _ := session.StreamStats()

	g.mu.Lock()
	budget, level, decision := g.budget, g.level, g.decision
	g.mu.Unlock()

	perSession, calibrated, samples := g.calib.snapshot()
	tcpStats := connlimit.Snapshot()

	return Stats{
		Enabled:           true,
		Level:             string(level),
		Source:            string(sample.Source),
		Total:             sample.Total,
		Avail:             sample.Avail,
		Budget:            budget,
		GoMemLimit:        debug.SetMemoryLimit(-1),
		HeapInuse:         int64(memStats.HeapInuse),
		HeapSys:           int64(memStats.HeapSys),
		Goroutines:        runtime.NumGoroutine(),
		Sessions:          natStats.Total,
		PerSession:        perSession,
		Calibrated:        calibrated,
		Calibrations:      samples,
		MaxSessions:       int64(natTotal),
		MaxPerHost:        int64(natPerHost),
		LfexpMaxLive:      int64(maxLive),
		LfexpMaxIdle:      int64(maxIdle),
		LfexpMaxStrm:      maxStrm,
		LfexpLive:         int64(live),
		LfexpIdle:         int64(idle),
		TCPTotal:          int64(tcpStats.Total),
		TCPMaxTotal:       tcpStats.MaxTotal,
		TCPMaxPerHost:     tcpStats.MaxPerHost,
		ProxiedTotal:      int64(tcpStats.Proxied),
		ProxiedMaxTotal:   tcpStats.MaxProxied,
		ProxiedMaxPerHost: tcpStats.MaxProxiedPerHost,
		DroppedIdle:       g.droppedIdle.Load(),
		ReliefCount:       g.reliefCount.Load(),
		UDPTimeoutSec:     g.udpTimeoutS.Load(),
		Decision:          decision,
	}
}

// ── 自校准：每条会话的真实开销 ────────────────────────────────────────
//
// 不写死的原因：不同构建的 UDP 缓冲是 8KB/16KB，不同平台的隧道会话成本差一个
// 数量级；写死的数字换一台设备就是错的。这里用 HeapInuse 与活跃会话数的
// **增量比**现场测量，只在前几次拿到有效增量后启用，之前用保守兜底值。
type calibration struct {
	mu sync.Mutex

	lastSessions int64
	lastLfexp    int64
	lastHeap     int64
	primed       bool
	per          int64
	samples      int64
}

func (c *calibration) observe(natSessions, lfexpSessions, heap int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.primed {
		c.lastSessions, c.lastLfexp, c.lastHeap, c.primed = natSessions, lfexpSessions, heap, true
		return
	}
	deltaNat := natSessions - c.lastSessions
	deltaLfexp := lfexpSessions - c.lastLfexp
	deltaHeap := heap - c.lastHeap
	c.lastSessions, c.lastLfexp, c.lastHeap = natSessions, lfexpSessions, heap

	// 三个必要条件，少一个就不采信：
	//  1. nat 会话有足够增量（否则差分被噪声淹没）；
	//  2. 堆确实长高了；
	//  3. **隧道会话基本没动** —— 否则这段堆增长该算到 lfexp 头上
	if deltaNat < calibrationMinDelta || deltaHeap <= 0 {
		return
	}
	if deltaLfexp > deltaNat/2 || deltaLfexp < -deltaNat/2 {
		return
	}

	per := deltaHeap / deltaNat
	if per < minPerSession {
		per = minPerSession // ΔHeap 被 GC 掩盖时不采信过小值（夹到下限是保守方向）
	}
	// ⚠️ 高侧**不夹到上限，而是整条丢弃**：ΔHeap 里混进非会话增长（缓存/缓冲、
	// GC 抬高堆目标）时，比值会远超单条会话的真实成本。夹到 48KiB 等于把这种噪声
	// 永久记成"会话很贵"，后果是**内存越大、UDP 配额反而越小** —— 实测 249：
	// 堆涨到 225MB 而会话仅 22 条 → 49146B/条（撞上限）→ nat 全局配额从 26399
	// 掉到 5365。丢弃后沿用上一个可信值，等真正"会话能解释"的窗口再更新。
	if per > maxPerSession {
		return
	}
	if c.per <= 0 {
		c.per = per
	} else if per > c.per {
		c.per = (c.per*3 + per) / 4 // 变大靠拢快（保守）
	} else {
		c.per = (c.per*7 + per) / 8
	}
	c.samples++
}

func (c *calibration) perSession() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.perSessionLocked()
}

func (c *calibration) perSessionLocked() int64 {
	if c.per <= 0 {
		return defaultPerSession
	}
	return c.per
}

func (c *calibration) snapshot() (per int64, calibrated bool, samples int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.perSessionLocked(), c.per > 0, c.samples
}

// ── 小工具 ────────────────────────────────────────────────────────────

func clampInt64(v, lo, hi int64) int64 {
	if hi > 0 && v > hi {
		v = hi
	}
	if v < lo {
		v = lo
	}
	return v
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// readMemStats 读取 Go 运行时内存统计。
// runtime.ReadMemStats 会短暂 STW（微秒级），只在治理 tick（>= 2s 一次）调用。
func readMemStats() runtime.MemStats {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m
}

// natSessionCount 当前 UDP nat 会话数
func natSessionCount() int64 { return nat.Snapshot().Total }

// natActiveHosts 当前仍有会话的设备数
func natActiveHosts() int64 { return int64(nat.Snapshot().TrackedHosts) }

// lfexpLiveCount 当前活跃隧道会话数
func lfexpLiveCount() int64 {
	live, _ := session.GlobalLiveStats()
	return int64(live)
}
