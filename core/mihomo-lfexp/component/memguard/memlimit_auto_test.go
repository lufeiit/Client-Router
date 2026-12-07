package memguard

import (
	"math"
	"testing"
)

// 这条规则决定「升内存后配额会不会自动变大」：
//   - 显式上限（面板天花板 / LFEXP_CORE_GOMEMLIMIT）→ 绝不抬高；
//   - 仅保守起始值（lfrouterd 会附 LFEXP_CORE_GOMEMLIMIT_AUTO）→ 按预算抬高。
//
// 2026-09-29 踩过：249 内存 592MB→2G，各项配额却仍按 64MiB 推导，就是因为这里只会
// 往下压、从不往上抬。
func TestPickGoLimit(t *testing.T) {
	const (
		small = int64(64 << 20)
		big   = int64(256 << 20)
	)
	cases := []struct {
		name       string
		budget     int64
		current    int64
		allowRaise bool
		want       int64
	}{
		{"显式更保守时不抬高", big, small, false, small},
		{"显式更宽松时用预算（收紧）", small, big, false, small},
		{"当前不限（MaxInt64）用预算", big, math.MaxInt64, false, big},
		{"当前为 0（读不到）用预算", big, 0, false, big},
		{"允许抬高：内存变充裕 → 预算变大", big, small, true, big},
		{"允许抬高：内存变紧张 → 预算变小（自动压低）", small, big, true, small},
	}
	for _, c := range cases {
		if got := pickGoLimit(c.budget, c.current, c.allowRaise); got != c.want {
			t.Errorf("%s: pickGoLimit(%d,%d,%v) = %d, want %d",
				c.name, c.budget, c.current, c.allowRaise, got, c.want)
		}
	}
}

// 自动推导的封顶值必须与面板可设的「内核内存天花板」上限（32~1024MB）对齐：
// 否则大内存设备会出现「面板能填 1024、自动却只给到 256」的落差（2026-09-29 用户口径）。
func TestDefaultMaxBudgetMatchesPanelMax(t *testing.T) {
	if DefaultMaxBudget != 1024<<20 {
		t.Fatalf("DefaultMaxBudget = %dMiB，应等于面板上限 1024MiB", DefaultMaxBudget>>20)
	}
}

// 小设备安全性：用户担心 33% 在 128MB 物理内存的设备上会把内核喂太胖。
// 这里把各档设备算出的预算钉住（inuse 取 20MiB，接近实测空载堆）：
//
//	budget = clamp(avail/3, 32MiB 地板, min(1024MiB, avail×60%))，且不低于 inuse×1.5（≤avail×80%）
//
// 关键结论：抬高只可能发生在 **avail > 192MiB** 时（avail/3 > 64MiB）——
// 也就是说 ≤256MB 物理内存的设备根本碰不到「自动抬高」，行为与旧版（固定 64MiB）一致。
func TestComputeBudgetSmallDevices(t *testing.T) {
	const inuse = 20 << 20
	cases := []struct {
		device string
		total  int64
		avail  int64
		want   int64 // MiB
	}{
		{"128MB 设备（空闲 70MB）", 128 << 20, 70 << 20, 32},   // 地板 32MiB（avail/3 只有 23MiB）
		{"256MB 设备（空闲 150MB）", 256 << 20, 150 << 20, 50}, // avail/3
		{"512MB 设备（空闲 350MB）", 512 << 20, 350 << 20, 116},
		{"1GB 设备（空闲 700MB）", 1 << 30, 700 << 20, 233},
		{"2GB 设备（空闲 1500MB）", 1907 << 20, 1500 << 20, 500},
		{"大内存设备（空闲 6GB）→ 封顶", 8 << 30, 6 << 30, 1024},
	}
	for _, c := range cases {
		g := &governor{}
		g.lastHeapInuse.Store(inuse)
		opts := Options{Ratio: DefaultRatio, MinBudget: DefaultMinBudget, MaxBudget: DefaultMaxBudget}
		opts.normalize()
		got := g.computeBudget(Sample{Total: c.total, Avail: c.avail}, opts) >> 20
		if got != c.want {
			t.Errorf("%s: 预算 = %dMiB, want %dMiB", c.device, got, c.want)
		}
	}

	// 边界：avail=192MiB 时恰好等于旧的固定值 64MiB —— 再往上才会「变大」，
	// 所以 ≤256MB 物理内存的设备行为与改动前完全一致。
	g := &governor{}
	g.lastHeapInuse.Store(inuse)
	opts := Options{Ratio: DefaultRatio, MinBudget: DefaultMinBudget, MaxBudget: DefaultMaxBudget}
	opts.normalize()
	if got := g.computeBudget(Sample{Total: 512 << 20, Avail: 192 << 20}, opts) >> 20; got != 64 {
		t.Errorf("avail=192MiB 应恰好等于旧固定值 64MiB，实际 %dMiB", got)
	}
	if got := g.computeBudget(Sample{Total: 512 << 20, Avail: 200 << 20}, opts) >> 20; got <= 64 {
		t.Errorf("avail=200MiB 应已超过旧固定值，实际 %dMiB", got)
	}
}

func TestAllowRaiseRuntimeLimit(t *testing.T) {
	t.Setenv(envMemLimitAuto, "")
	if allowRaiseRuntimeLimit() {
		t.Fatal("未标记时不应允许抬高（显式上限语义）")
	}
	for _, v := range []string{"1", "true", "yes"} {
		t.Setenv(envMemLimitAuto, v)
		if !allowRaiseRuntimeLimit() {
			t.Fatalf("%q 应视为允许抬高", v)
		}
	}
	for _, v := range []string{"0", "false", "no"} {
		t.Setenv(envMemLimitAuto, v)
		if allowRaiseRuntimeLimit() {
			t.Fatalf("%q 不应视为允许抬高", v)
		}
	}
}
