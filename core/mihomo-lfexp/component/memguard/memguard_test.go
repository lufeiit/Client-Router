package memguard

import (
	"testing"
)

func TestParseLimit(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
		ok   bool
	}{
		{"max", 0, false},
		{"", 0, false},
		{" 2147483648\n", 2147483648, true},
		// cgroup v1 的"不限制"哨兵值
		{"9223372036854771712", 0, false},
		{"not-a-number", 0, false},
		{"-1", 0, false},
	}
	for _, c := range cases {
		got, ok := parseLimit(c.raw)
		if ok != c.ok || got != c.want {
			t.Errorf("parseLimit(%q) = (%d,%v)，期望 (%d,%v)", c.raw, got, ok, c.want, c.ok)
		}
	}
}

func TestMeminfoBytes(t *testing.T) {
	data := "MemTotal:        1024000 kB\nMemFree:          512000 kB\nMemAvailable:    800000 kB\n"
	if v, ok := meminfoBytes(data, "MemTotal"); !ok || v != 1024000*1024 {
		t.Fatalf("MemTotal 解析错误: %d %v", v, ok)
	}
	if v, ok := meminfoBytes(data, "MemAvailable"); !ok || v != 800000*1024 {
		t.Fatalf("MemAvailable 解析错误: %d %v", v, ok)
	}
	if _, ok := meminfoBytes(data, "NotExist"); ok {
		t.Fatal("不存在的字段不应返回 ok")
	}
}

func TestReserveFor(t *testing.T) {
	// 5% 且钳在 [16MiB, 64MiB]
	cases := map[int64]int64{
		64 << 20:   reserveMin,                             // 极小设备取地板
		1024 << 20: (1024 << 20) * reserveMinPercent / 100, // 1GiB → 5%
		8192 << 20: reserveMax,                             // 大内存取天花板
	}
	for total, want := range cases {
		if got := reserveFor(total); got != want {
			t.Errorf("reserveFor(%d MiB) = %d MiB，期望 %d MiB", total>>20, got>>20, want>>20)
		}
	}
}

func TestClassify(t *testing.T) {
	total := int64(1024) << 20
	reserve := reserveFor(total)

	cases := []struct {
		avail int64
		want  Level
	}{
		{reserve * 3, LevelNormal},
		{reserve * 2, LevelNormal},
		{reserve + reserve/2, LevelNormal}, // 只是"不宽裕"，不是"要出事"
		{reserve - 1, LevelTight},          // 低于预留线才算紧张
		{reserve/2 - 1, LevelCritical},     // 连一半预留线都不到
		{8 << 20, LevelCritical},
	}
	for _, c := range cases {
		got := classify(Sample{Total: total, Avail: c.avail})
		if got != c.want {
			t.Errorf("classify(avail=%dMiB) = %s，期望 %s", c.avail>>20, got, c.want)
		}
	}
	if got := classify(Sample{}); got != LevelNormal {
		t.Errorf("无效采样应视为正常，实际 %s", got)
	}
}

// 249 实测（2026-09-24）：1GB 的机器上只剩 97MiB 可用（其它服务 + tmpfs 占着），
// 旧判据（低于预留线×2 = 104MiB 即 tight）让它**永远**处于 tight：每轮丢空闲隧道
// 会话、UDP 空闲超时压到 15s、TCP 全局上限压到 512 —— 6 小时拒绝新连接 64 次，
// 用户看到的就是"国内网站经常打不开"。整机还有近百兆可用时不该自伤。
func TestClassifyDoesNotStarveOnBusyMachine(t *testing.T) {
	// 四个数字都取自 249 的 /proc/meminfo
	const total = int64(1066624) << 10 // MemTotal
	if got := classify(Sample{Total: total, Avail: 97 << 20}); got != LevelNormal {
		t.Fatalf("整机尚余 97MiB 可用时判为 %s，期望 normal（旧判据在此永远 tight）", got)
	}
	if got := classify(Sample{Total: total, Avail: 30 << 20}); got != LevelTight {
		t.Fatalf("可用 30MiB（低于预留线）应判 tight，实际 %s", got)
	}
	if got := classify(Sample{Total: total, Avail: 20 << 20}); got != LevelCritical {
		t.Fatalf("可用 20MiB（不到预留线一半）应判 critical，实际 %s", got)
	}
}

// 软上限不得低于自身在用堆：实测 249 上 go-mem-limit 32MiB 而 heap-inuse 58MiB，
// Go 于是常态化 GC + 归还内存，CPU 抖动（load 长期 1.3+）而内存并没省下来。
func TestComputeBudgetNotBelowLiveHeap(t *testing.T) {
	opts := Options{Ratio: DefaultRatio, MinBudget: DefaultMinBudget, MaxBudget: DefaultMaxBudget}
	opts.normalize()
	g := &governor{}
	sample := Sample{Total: int64(1066624) << 10, Avail: 98 << 20}
	base := g.computeBudget(sample, opts)

	g.lastHeapInuse.Store(58 << 20)
	got := g.computeBudget(sample, opts)
	if got <= base {
		t.Fatalf("在用堆 58MiB 时预算应变大，实际 %dMiB（无堆时 %dMiB）", got>>20, base>>20)
	}
	if got < 58<<20 {
		t.Fatalf("预算 %dMiB 仍低于在用堆 58MiB，Go 会常态化 GC", got>>20)
	}
	if limit := sample.Avail * heapFloorMaxAvailPercent / 100; got > limit {
		t.Fatalf("预算 %dMiB 超过可用内存的 %d%%，地板不该自噬", got>>20, heapFloorMaxAvailPercent)
	}

	// 显式天花板必须优先：用户/安装脚本明确设定的上限不能被地板抬破
	explicit := Options{Ratio: DefaultRatio, MinBudget: DefaultMinBudget, MaxBudget: 40 << 20}
	explicit.normalize()
	if got := g.computeBudget(sample, explicit); got != 40<<20 {
		t.Fatalf("显式天花板 40MiB 应生效，实际 %dMiB", got>>20)
	}
}

// 配额地板必须能装下一个家庭局域网：一台设备几十上百条 TCP 连接很常见，
// 几台设备同时看视频就能到 2000+（旧地板 512 的效果是直接拒绝新连接）。
func TestQuotaFloorsFitHousehold(t *testing.T) {
	small := deriveQuotas(absoluteMinBudget, LevelNormal, 4, 8<<10, 4)
	if small.TCPConns < 2048 {
		t.Fatalf("极小预算下 TCP 全局配额 %d，低于家用底线 2048", small.TCPConns)
	}
	if small.ProxiedConns < minProxiedConns {
		t.Fatalf("出节点配额 %d 低于地板 %d", small.ProxiedConns, minProxiedConns)
	}
	// 出节点这一维必须比「所有连接」那一维小：直连不吃它
	if small.ProxiedConns >= small.TCPConns {
		t.Fatalf("出节点配额 %d 不应超过管道配额 %d", small.ProxiedConns, small.TCPConns)
	}
	// 紧张档位时它跟着收缩
	tight := deriveQuotas(absoluteMinBudget, LevelTight, 4, 8<<10, 4)
	if tight.ProxiedConns >= small.ProxiedConns {
		t.Fatalf("tight 档未收缩出节点配额：%d vs %d", tight.ProxiedConns, small.ProxiedConns)
	}
}

func TestComputeBudget(t *testing.T) {
	opts := Options{Ratio: DefaultRatio, MinBudget: DefaultMinBudget, MaxBudget: DefaultMaxBudget}
	opts.normalize()
	g := &governor{}

	// 充裕：6GiB 可用 → 2GiB，被天花板 1024MiB 截断
	if got := g.computeBudget(Sample{Total: 8 << 30, Avail: 6 << 30}, opts); got != DefaultMaxBudget {
		t.Errorf("充裕设备应取天花板 %dMiB，实际 %dMiB", DefaultMaxBudget>>20, got>>20)
	}

	// 中等：300MiB 可用 → 100MiB
	if got := g.computeBudget(Sample{Total: 1024 << 20, Avail: 300 << 20}, opts); got>>20 != 100 {
		t.Errorf("300MiB 可用应得 100MiB 预算，实际 %dMiB", got>>20)
	}

	// 地板生效：60MiB 可用 → 1/3 = 20MiB → 地板 32MiB；但安全网
	//（不超过可用内存 60% = 36MiB）不触发 → 32MiB
	if got := g.computeBudget(Sample{Total: 128 << 20, Avail: 60 << 20}, opts); got != DefaultMinBudget {
		t.Errorf("60MiB 可用应得地板 %dMiB，实际 %dMiB", DefaultMinBudget>>20, got>>20)
	}

	// 安全网：15MiB 可用 → 地板 32MiB 会被 60% 上限（9MiB）压到 9MiB，
	// 再被绝对底线抬到 16MiB
	if got := g.computeBudget(Sample{Total: 64 << 20, Avail: 15 << 20}, opts); got != absoluteMinBudget {
		t.Errorf("极小可用内存应收敛到绝对底线 %dMiB，实际 %dMiB", absoluteMinBudget>>20, got>>20)
	}
}

// TestDeriveIdleBudget 锁定空闲会话预算：它必须随**池数**走。
//
// 背景（249 实测）：池是每节点一个（209 个），而旧公式 maxLive/4 只跟预算挂钩，
// 得到 102 个名额 ⇒ 平均每池 0.49 条，归还第二条就撞全局上限被丢弃
// （PUT refuse 与 GET idle empty 成对出现，约占归还量的 10%）。
func TestDeriveIdleBudget(t *testing.T) {
	cases := []struct {
		desc    string
		maxLive int64
		pools   int64
		want    int64
	}{
		{"池数充足：按池数×每池保留数", 408, 60, 120},
		{"池数超过上界：收到 maxLive/2", 408, 209, 204},
		{"池数为 0：退回原下界 maxLive/4", 408, 0, 102},
		{"池数很少：不低于原下界", 408, 4, 102},
		{"critical 档 maxLive 减半后同样收缩", 204, 209, 102},
		{"maxLive 极小时不低于 minLfexpIdle", 32, 100, 16},
		{"池数爆炸：不突破 maxLfexpIdle", 32768, 100000, 1024},
	}
	for _, tc := range cases {
		if got := deriveIdleBudget(tc.maxLive, tc.pools); got != tc.want {
			t.Errorf("%s: deriveIdleBudget(maxLive=%d, pools=%d) = %d, want %d",
				tc.desc, tc.maxLive, tc.pools, got, tc.want)
		}
	}
}

// TestDeriveQuotasPassesPoolCount 防止「改了签名但没透传」的回归：
// deriveQuotas 必须把池数转给 idle 推导，否则 idle 又变回与池数无关的固定值。
func TestDeriveQuotasPassesPoolCount(t *testing.T) {
	const goLimit = 64 << 20
	small := deriveQuotas(goLimit, LevelNormal, 1, 8<<10, 1).LfexpIdle
	large := deriveQuotas(goLimit, LevelNormal, 1, 8<<10, 4096).LfexpIdle
	if large <= small {
		t.Errorf("池数增加后 idle 未增长（small=%d large=%d），说明池数没有透传到 idle 推导", small, large)
	}
}

// TestDeriveShareLimit 锁定「每会话最大共享流数」的推导：
// 基础值 = maxStreams/maxLive（同一资源的两面，避免两处各写一个数），
// 再按内存压力档位降级，上限卡在 maxShareLimit。
func TestDeriveShareLimit(t *testing.T) {
	cases := []struct {
		desc       string
		maxStreams int64
		maxLive    int64
		level      Level
		want       int64
	}{
		{"normal：基础值 = 流上限/会话上限", 1024, 512, LevelNormal, 2},
		{"tight：+1", 768, 384, LevelTight, 3},
		{"critical：×2 后撞上限", 512, 256, LevelCritical, 4},
		{"比值很大时卡在上限", 4096, 512, LevelNormal, 4},
		{"maxLive 为 0 时不除零", 1024, 0, LevelNormal, 4},
		{"比值小于 1 时至少 1", 64, 512, LevelNormal, 1},
	}
	for _, tc := range cases {
		if got := deriveShareLimit(tc.maxStreams, tc.maxLive, tc.level); got != tc.want {
			t.Errorf("%s: deriveShareLimit(%d, %d, %v) = %d, want %d",
				tc.desc, tc.maxStreams, tc.maxLive, tc.level, got, tc.want)
		}
	}
}

// TestDeriveQuotasCarriesShareLimit 防止「加了字段但忘了赋值」：
// Quotas 必须带上共享额度，否则 /mem/preview 与 Web 联动看不到它。
func TestDeriveQuotasCarriesShareLimit(t *testing.T) {
	const goLimit = 64 << 20
	for _, level := range []Level{LevelNormal, LevelTight, LevelCritical} {
		q := deriveQuotas(goLimit, level, 1, 8<<10, 100)
		if q.ShareLimit < 1 || q.ShareLimit > maxShareLimit {
			t.Errorf("%v 档 ShareLimit=%d 越界 [1,%d]", level, q.ShareLimit, maxShareLimit)
		}
	}
	if deriveQuotas(goLimit, LevelCritical, 1, 8<<10, 100).ShareLimit <=
		deriveQuotas(goLimit, LevelNormal, 1, 8<<10, 100).ShareLimit {
		t.Error("内存压力更大时共享额度应更大（会话更稀缺，共享价值更高）")
	}
}

// TestDeriveQuotasCarriesLocalConns 本地 socket 配额必须由同一份内存预算推出：
// 用户调大「内存天花板」时它跟着涨，内存压力大时它收紧，且单设备配额不超全局。
func TestDeriveQuotasCarriesLocalConns(t *testing.T) {
	small := deriveQuotas(64<<20, LevelNormal, 4, 8<<10, 100)
	large := deriveQuotas(512<<20, LevelNormal, 4, 8<<10, 100)
	if small.LocalConns < minLocalConns || small.LocalConns > maxLocalConns {
		t.Errorf("64MiB: LocalConns=%d 越界 [%d,%d]", small.LocalConns, minLocalConns, maxLocalConns)
	}
	if large.LocalConns <= small.LocalConns {
		t.Errorf("预算变大时 LocalConns 应变大：64MiB=%d 512MiB=%d", small.LocalConns, large.LocalConns)
	}
	if small.LocalPerSession > small.LocalConns {
		t.Errorf("单会话配额 %d 不应超过全局 %d", small.LocalPerSession, small.LocalConns)
	}
	if small.LocalPerSession < minLocalPerSession {
		t.Errorf("单会话配额 %d 低于地板 %d", small.LocalPerSession, minLocalPerSession)
	}
	critical := deriveQuotas(64<<20, LevelCritical, 4, 8<<10, 100)
	if critical.LocalConns >= small.LocalConns {
		t.Errorf("内存紧张时 LocalConns 应收紧：normal=%d critical=%d", small.LocalConns, critical.LocalConns)
	}
}

// TestDeriveQuotasLocalConnsFollowsHostCount 设备多时单台配额不能照着全局给，
// 否则先来的设备会把整个预算占满。
func TestDeriveQuotasLocalConnsFollowsHostCount(t *testing.T) {
	one := deriveQuotas(64<<20, LevelNormal, 1, 8<<10, 100)
	many := deriveQuotas(64<<20, LevelNormal, 8, 8<<10, 100)
	if many.LocalPerSession >= one.LocalPerSession {
		t.Errorf("设备多时单台配额应收紧：1台=%d 8台=%d", one.LocalPerSession, many.LocalPerSession)
	}
	if many.LocalConns != one.LocalConns {
		t.Logf("全局配额随设备数变化：%d -> %d", one.LocalConns, many.LocalConns)
	}
}

func TestRateLimitFastDownSlowUp(t *testing.T) {
	g := &governor{budget: 100 << 20}

	// 放宽：每轮最多 +10%+1MiB
	got := g.rateLimit(200<<20, false)
	if got > 111<<20+1 || got < 110<<20 {
		t.Errorf("放宽应限速到 ~111MiB，实际 %dMiB", got>>20)
	}

	// 收紧：立即生效
	if got := g.rateLimit(50<<20, false); got != 50<<20 {
		t.Errorf("收紧应立即生效，实际 %dMiB", got>>20)
	}

	// 首轮不受限速影响
	g.budget = 1 << 20
	if got := g.rateLimit(200<<20, true); got != 200<<20 {
		t.Errorf("首轮应直接采用目标值，实际 %dMiB", got>>20)
	}
}

func TestCalibration(t *testing.T) {
	var c calibration

	// 未预热前不产生估计
	c.observe(100, 0, 10<<20)
	if _, ok, _ := c.snapshot(); ok {
		t.Fatal("首次采样只做基线，不应产生校准值")
	}
	if c.perSession() != defaultPerSession {
		t.Fatalf("校准前应用兜底值，实际 %d", c.perSession())
	}

	// +100 条 nat 会话、堆 +1MiB → 约 10KiB/条
	c.observe(200, 0, 11<<20)
	per, ok, samples := c.snapshot()
	if !ok || samples != 1 {
		t.Fatalf("应产生一次校准，实际 ok=%v samples=%d", ok, samples)
	}
	if per < 9<<10 || per > 12<<10 {
		t.Fatalf("单条开销应约 10KiB，实际 %d", per)
	}

	// 增量太小（噪声）不采信
	before := per
	c.observe(202, 0, 12<<20)
	if c.per != before {
		t.Fatalf("Δnat<8 不应改变估计：%d -> %d", before, c.per)
	}

	// 过小值被夹到下限（ΔHeap 被 GC 掩盖）
	var c2 calibration
	c2.observe(0, 0, 10<<20)
	c2.observe(1000, 0, 10<<20+1000) // 1 字节/条
	if c2.perSession() != minPerSession {
		t.Fatalf("过小值应夹到下限 %d，实际 %d", minPerSession, c2.perSession())
	}

	// 过大值**整条丢弃**（启动期堆增长被误算入会话开销的典型情形）：
	// 旧实现夹到 maxPerSession，等于把非会话内存永久记成「会话很贵」，
	// 实测后果是内存越大、UDP 配额越小（26399 → 5365）。
	var c3 calibration
	c3.observe(0, 0, 10<<20)
	c3.observe(100, 0, 10<<20+100<<20) // 1MiB/条 → 远超单条会话可能的值
	if _, ok, _ := c3.snapshot(); ok {
		t.Fatal("超出上限的增量比不应被采信（应整条丢弃，而不是夹到上限）")
	}
	if c3.perSession() != defaultPerSession {
		t.Fatalf("丢弃后应回退默认值 %d，实际 %d", defaultPerSession, c3.perSession())
	}

	// 隧道会话同时增长时不得采信（那段堆增长不属于 nat）
	var c4 calibration
	c4.observe(0, 0, 10<<20)
	c4.observe(100, 100, 12<<20)
	if _, ok, _ := c4.snapshot(); ok {
		t.Fatal("lfexp 同时增长时不应采信 nat 开销")
	}
}

func TestReadOnLinux(t *testing.T) {
	s := Read()
	if !s.Valid() {
		t.Fatalf("本机应能读到有效内存信息，实际 %+v", s)
	}
	if s.Avail > s.Total {
		t.Fatalf("可用内存不应大于总量: %+v", s)
	}
	if s.Source == SourceUnknown {
		t.Fatalf("来源不应为 unknown: %+v", s)
	}
}

func TestGuardProbeValidOnLinux(t *testing.T) {
	availKB, marginKB, ok := guardProbe()
	if !ok {
		t.Fatal("本机探针应有效")
	}
	if availKB <= 0 {
		t.Fatalf("可用内存应为正值，实际 %dKB", availKB)
	}
	// margin = avail − reserve，可能为负（内存极度紧张），但不该是 0 以外的怪值
	if marginKB == 0 && availKB != reserveFor(Read().Total)/1024 {
		t.Logf("margin=%dKB avail=%dKB（可能刚好等于预留线）", marginKB, availKB)
	}
}
