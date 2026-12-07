package nat

import (
	"net/netip"
	"sync/atomic"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

// fakeSender 是最小的 PacketSender 实现，只记录是否被关闭
type fakeSender struct {
	closed atomic.Bool
}

func (f *fakeSender) Send(C.PacketAdapter)                   {}
func (f *fakeSender) Process(C.PacketConn, C.WriteBackProxy) {}
func (f *fakeSender) Close()                                 { f.closed.Store(true) }
func (f *fakeSender) DoSniff(*C.Metadata) error              { return nil }
func (f *fakeSender) AddMapping(*C.Metadata, *C.Metadata)    {}
func (f *fakeSender) RestoreReadFrom(addr netip.Addr) netip.Addr {
	return addr
}

func trackLimits(t *testing.T) {
	t.Helper()
	SetLimits(DefaultMaxSessions, DefaultMaxSessionsPerHost)
	t.Cleanup(func() { SetLimits(DefaultMaxSessions, DefaultMaxSessionsPerHost) })
}

// maker 计数：用于断言"被拒绝时不分配任何资源"
func countingMaker(calls *atomic.Int64, sender *fakeSender) func() C.PacketSender {
	return func() C.PacketSender {
		calls.Add(1)
		return sender
	}
}

func TestHostQuotaOnlyAffectsOffender(t *testing.T) {
	trackLimits(t)
	SetLimits(0, 2) // 全局不限，单设备 2 条
	table := New()

	offender := "192.168.100.14"
	for i := 0; i < 2; i++ {
		key := offender + ":" + string(rune('1'+i))
		if _, _, err := table.GetOrCreate(key, func() C.PacketSender { return &fakeSender{} }); err != nil {
			t.Fatalf("第 %d 条会话不应被拒绝: %v", i+1, err)
		}
	}

	// 第 3 条：拒绝，且不分配 sender
	calls := atomic.Int64{}
	_, _, err := table.GetOrCreate(offender+":3", countingMaker(&calls, &fakeSender{}))
	if err != ErrHostSessionLimit {
		t.Fatalf("期望 ErrHostSessionLimit，实际 %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("被拒绝时不应调用 maker（实际调用 %d 次）", calls.Load())
	}

	// 同网段其他设备不受影响
	if _, _, err := table.GetOrCreate("192.168.100.150:1", func() C.PacketSender { return &fakeSender{} }); err != nil {
		t.Fatalf("其他设备不应受影响: %v", err)
	}
}

func TestGlobalLimitRecyclesOldest(t *testing.T) {
	trackLimits(t)
	SetLimits(4, 0) // 全局 4 条，单设备不限
	table := New()

	closerCalled := make(chan struct{}, 1)
	first := "10.0.0.1:1"
	for _, key := range []string{first, "10.0.0.2:1", "10.0.0.3:1", "10.0.0.4:1"} {
		key := key
		if _, _, err := table.GetOrCreate(key, func() C.PacketSender { return &fakeSender{} }); err != nil {
			t.Fatalf("创建 %s 失败: %v", key, err)
		}
		if key == first {
			table.AttachCloser(key, func() { closerCalled <- struct{}{} })
		}
	}

	// 第 5 条：应回收最旧的（first），而不是拒绝新会话
	if _, _, err := table.GetOrCreate("10.0.0.5:1", func() C.PacketSender { return &fakeSender{} }); err != nil {
		t.Fatalf("全局满时应回收最旧会话而不是拒绝: %v", err)
	}

	select {
	case <-closerCalled:
	default:
		t.Fatal("最旧的会话应被断开（closer 未被调用）")
	}
	if _, ok := table.mapping.Load(first); ok {
		t.Fatal("最旧的会话应已从表中摘除")
	}
	if got := table.guard.total.Load(); got != 4 {
		t.Fatalf("回收后会话数应为 4，实际 %d", got)
	}
}

func TestGlobalLimitRejectsWhenNothingToRecycle(t *testing.T) {
	trackLimits(t)
	SetLimits(1, 0)
	table := New()

	if _, _, err := table.GetOrCreate("10.0.0.1:1", func() C.PacketSender { return &fakeSender{} }); err != nil {
		t.Fatalf("首条会话失败: %v", err)
	}
	// FIFO 里只剩 1 条，回收它就是"把新会话换进来"，等价于允许
	if _, _, err := table.GetOrCreate("10.0.0.2:1", func() C.PacketSender { return &fakeSender{} }); err != nil {
		t.Fatalf("应通过回收解决而不是拒绝: %v", err)
	}
	if table.guard.total.Load() != 1 {
		t.Fatalf("会话数应保持 1，实际 %d", table.guard.total.Load())
	}
}

func TestDeleteFreesQuota(t *testing.T) {
	trackLimits(t)
	SetLimits(0, 1)
	table := New()

	key := "10.0.0.1:1"
	if _, _, err := table.GetOrCreate(key, func() C.PacketSender { return &fakeSender{} }); err != nil {
		t.Fatalf("首条会话失败: %v", err)
	}
	if _, _, err := table.GetOrCreate("10.0.0.1:2", func() C.PacketSender { return &fakeSender{} }); err != ErrHostSessionLimit {
		t.Fatalf("期望配额拒绝，实际 %v", err)
	}

	table.Delete(key)
	if table.guard.total.Load() != 0 {
		t.Fatalf("删除后计数应为 0，实际 %d", table.guard.total.Load())
	}
	if _, _, err := table.GetOrCreate("10.0.0.1:2", func() C.PacketSender { return &fakeSender{} }); err != nil {
		t.Fatalf("配额释放后应可创建: %v", err)
	}

	// 重复删除不能把计数减成负数
	table.Delete(key)
	if table.guard.total.Load() != 1 {
		t.Fatalf("重复删除不应影响计数，实际 %d", table.guard.total.Load())
	}
}

func TestDeleteIfIgnoresStaleSender(t *testing.T) {
	trackLimits(t)
	SetLimits(1, 0)
	table := New()

	key := "10.0.0.1:1"
	old := &fakeSender{}
	if _, _, err := table.GetOrCreate(key, func() C.PacketSender { return old }); err != nil {
		t.Fatalf("创建失败: %v", err)
	}

	// 全局满 → 该会话被回收
	if _, _, err := table.GetOrCreate("10.0.0.2:1", func() C.PacketSender { return &fakeSender{} }); err != nil {
		t.Fatalf("回收创建失败: %v", err)
	}

	// 同一 key 被新会话复用
	fresh := &fakeSender{}
	if _, _, err := table.GetOrCreate(key, func() C.PacketSender { return fresh }); err != nil {
		t.Fatalf("复用 key 失败: %v", err)
	}

	// 旧协程收尾：不能误删新会话
	table.DeleteIf(key, old)
	if item, ok := table.mapping.Load(key); !ok || item.PacketSender != C.PacketSender(fresh) {
		t.Fatal("旧协程的 DeleteIf 不应删掉新会话")
	}
	if table.guard.total.Load() != 1 {
		t.Fatalf("会话数应为 1，实际 %d", table.guard.total.Load())
	}
}

func TestUnlimited(t *testing.T) {
	trackLimits(t)
	SetLimits(-1, -1)
	table := New()

	for i := 0; i < 50; i++ {
		key := "10.0.0.9:" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		if _, _, err := table.GetOrCreate(key, func() C.PacketSender { return &fakeSender{} }); err != nil {
			t.Fatalf("不限制时不应拒绝: %v", err)
		}
	}
}

func TestAttachCloserOnClosedEntryClosesImmediately(t *testing.T) {
	trackLimits(t)
	SetLimits(1, 0)
	table := New()

	key := "10.0.0.1:1"
	entry := &entry{PacketSender: &fakeSender{}}
	table.mapping.Store(key, entry)

	entry.shutdown() // 此刻还没有 closer，直接关 sender

	closed := atomic.Bool{}
	table.AttachCloser(key, func() { closed.Store(true) })
	if !closed.Load() {
		t.Fatal("会话已被回收后登记 closer，应立即断开")
	}
}

func TestStatsAndTopHosts(t *testing.T) {
	trackLimits(t)
	SetLimits(0, 10)
	table := New()

	for i := 0; i < 3; i++ {
		_, _, _ = table.GetOrCreate("10.0.0.1:"+string(rune('1'+i)), func() C.PacketSender { return &fakeSender{} })
	}
	for i := 0; i < 5; i++ {
		_, _, _ = table.GetOrCreate("10.0.0.2:"+string(rune('1'+i)), func() C.PacketSender { return &fakeSender{} })
	}

	stats := table.Stats()
	if stats.Total != 8 {
		t.Fatalf("会话总数应为 8，实际 %d", stats.Total)
	}
	if stats.TrackedHosts != 2 {
		t.Fatalf("设备数应为 2，实际 %d", stats.TrackedHosts)
	}

	top := table.TopHosts(1)
	if len(top) != 1 || top[0].Host != "10.0.0.2" || top[0].Sessions != 5 {
		t.Fatalf("TopHosts 结果不正确: %+v", top)
	}
}

func TestHostOf(t *testing.T) {
	cases := map[string]string{
		"192.168.100.14:29135":        "192.168.100.14",
		"[fe80::1]:5353":              "fe80::1",
		"[2400:c620:2e:ec1c::1]:2052": "2400:c620:2e:ec1c::1",
		"weird-key":                   "weird-key",
		"":                            "",
	}
	for key, want := range cases {
		if got := hostOf(key); got != want {
			t.Errorf("hostOf(%q) = %q，期望 %q", key, got, want)
		}
	}
}

func TestEffectiveLimit(t *testing.T) {
	if got := EffectiveLimit(0, 8192); got != 8192 {
		t.Errorf("0 应回落到默认值，实际 %d", got)
	}
	if got := EffectiveLimit(-1, 8192); got != -1 {
		t.Errorf("负值应原样保留（不限制），实际 %d", got)
	}
	if got := EffectiveLimit(100, 8192); got != 100 {
		t.Errorf("正数应原样保留，实际 %d", got)
	}
}
