package netsafe

import (
	"context"
	"testing"
	"time"
)

func TestNormalizeFillsDefaults(t *testing.T) {
	var o Options
	o.normalize()
	if o.Interval != DefaultInterval {
		t.Fatalf("Interval = %v, want %v", o.Interval, DefaultInterval)
	}
	if o.WarnRatio != DefaultWarnRatio {
		t.Fatalf("WarnRatio = %v, want %v", o.WarnRatio, DefaultWarnRatio)
	}
	if o.FlushRatio != DefaultFlushRatio {
		t.Fatalf("FlushRatio = %v, want %v", o.FlushRatio, DefaultFlushRatio)
	}
	// MaxLimit 默认值按**内存**推导（每 32KiB 内存一条），不再固定天花板：
	// 固定 1<<20 在 1GB 机器上最坏能吃掉几百 MB。
	if want := maxLimitForMemory(memoryTotalBytes()); o.MaxLimit != want {
		t.Fatalf("MaxLimit = %d, want %d（按内存推导）", o.MaxLimit, want)
	}
	if o.Report == nil {
		t.Fatal("Report should default to a logger")
	}
}

// 上限必须随内存伸缩并钳住两端：小内存不再被允许冲到大数字（正是修这个的原因：
// 1GB 机器上 100 万条 conntrack 最坏能吃几百 MB），大内存也不会超过天花板。
func TestMaxLimitForMemory(t *testing.T) {
	cases := []struct {
		total int64
		want  int
	}{
		{0, DefaultMaxLimit},        // 读不到内存 → 保持旧行为（天花板）
		{64 << 20, minMaxLimit},     // 极小内存 → 地板
		{1 << 30, 32768},            // 1GB  → 32768（≈10MB）
		{4 << 30, 131072},           // 4GB  → 131072
		{64 << 30, DefaultMaxLimit}, // 大内存 → 天花板
	}
	for _, c := range cases {
		if got := maxLimitForMemory(c.total); got != c.want {
			t.Errorf("maxLimitForMemory(%d) = %d, want %d", c.total, got, c.want)
		}
	}
}

func TestNormalizeKeepsExplicitValues(t *testing.T) {
	reported := 0
	o := Options{
		Interval:   5 * time.Second,
		WarnRatio:  0.7,
		FlushRatio: 0.9,
		MaxLimit:   4096,
		Report:     func(string) { reported++ },
	}
	o.normalize()
	if o.Interval != 5*time.Second || o.WarnRatio != 0.7 || o.FlushRatio != 0.9 || o.MaxLimit != 4096 {
		t.Fatalf("explicit options overwritten: %+v", o)
	}
	o.Report("x")
	if reported != 1 {
		t.Fatalf("Report not preserved")
	}
}

func TestNormalizeRejectsOutOfRangeRatios(t *testing.T) {
	o := Options{WarnRatio: 1.5, FlushRatio: -1}
	o.normalize()
	if o.WarnRatio != DefaultWarnRatio || o.FlushRatio != DefaultFlushRatio {
		t.Fatalf("out-of-range ratios should fall back to defaults: %+v", o)
	}
}

// Start 在 ctx 取消后应能正常退出（短暂等待，不阻塞测试）。
func TestStartStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	Start(ctx, Options{
		Interval: 10 * time.Millisecond,
		Report:   func(string) {},
	})
	cancel()
	close(done)
	<-done
}
