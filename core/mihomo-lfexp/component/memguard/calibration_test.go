package memguard

import "testing"

// 校准必须只信「会话能解释的」增量。非会话内存增长（缓存/缓冲/GC 抬高堆目标）会让
// ΔHeap/ΔNat 爆掉；旧实现把它夹到 maxPerSession(48KiB) 就等于把噪声永久记成
// 「会话很贵」——实测后果是内存越大、UDP 配额越小（249：堆 225MB / 会话 22 条
// → 49146B/条 → nat 全局配额 26399 → 5365）。
func TestCalibrationRejectsNonSessionGrowth(t *testing.T) {
	const mib = int64(1 << 20)
	var c calibration

	// 第 1 次：只是基线，不产生样本
	c.observe(1000, 100, 20*mib)
	if c.perSession() != defaultPerSession {
		t.Fatalf("无样本时应回退默认值 %d", defaultPerSession)
	}

	// 健康窗口：会话 +10、堆 +10×12288 → 应学到 12288
	c.observe(1010, 100, 20*mib+10*12288)
	if got := c.perSession(); got != 12288 {
		t.Fatalf("健康窗口应学到 12288，实际 %d", got)
	}

	// 污染窗口：会话只 +10，堆却涨了 30MiB（非会话增长）→ 该条必须被丢弃
	c.observe(1020, 100, 50*mib+10*12288)
	if got := c.perSession(); got != 12288 {
		t.Fatalf("非会话增长不得污染校准：期望仍为 12288，实际 %d（说明又被夹到上限了）", got)
	}

	// 真实的高成本窗口（在区间内）仍要能被采信：会话 +1000、堆 +1000×40960
	prev := 50*mib + 10*12288
	c.observe(2020, 100, prev+1000*40960)
	if got := c.perSession(); got <= 12288 {
		t.Fatalf("合理的更高成本应让估值上行，实际 %d", got)
	}
	if got := c.perSession(); got > maxPerSession {
		t.Fatalf("估值不得超过上限 %d，实际 %d", maxPerSession, got)
	}

	// 过小值仍夹到下限（保守方向），不能因为 GC 掩盖而把成本估到 0
	var c2 calibration
	c2.observe(1000, 100, 20*mib)
	c2.observe(1100, 100, 20*mib+100) // ΔNat=100、ΔHeap 仅 100B → 1B/条
	if got := c2.perSession(); got < minPerSession {
		t.Fatalf("过小值应夹到下限 %d，实际 %d", minPerSession, got)
	}
}

// 隧道会话数变化过大时该窗口不能用来算 nat 单条成本（旧逻辑已有，这里锁定行为）。
func TestCalibrationIgnoresLfexpHeavyWindow(t *testing.T) {
	const mib = int64(1 << 20)
	var c calibration
	c.observe(1000, 100, 20*mib)
	c.observe(1010, 100, 20*mib+10*12288)
	base := c.perSession()

	// ΔNat=10 但 ΔLfexp=50（隧道会话涨得比 nat 多）→ 丢弃
	c.observe(1020, 150, 20*mib+10*12288+50*mib)
	if got := c.perSession(); got != base {
		t.Fatalf("隧道为主的窗口不应影响 nat 校准：期望 %d，实际 %d", base, got)
	}
}
