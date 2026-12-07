package connlimit

import (
	"errors"
	"net/netip"
	"sync"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func reset(t *testing.T) {
	t.Helper()
	global.mu.Lock()
	global.total = 0
	global.hosts = make(map[string]int)
	global.mu.Unlock()
	global.refusedHost.Store(0)
	global.refusedTotal.Store(0)
	global.overflowHosts.Store(false)

	proxied.mu.Lock()
	proxied.total = 0
	proxied.hosts = make(map[string]int)
	proxied.mu.Unlock()
	proxied.refusedHost.Store(0)
	proxied.refusedTotal.Store(0)

	SetLimits(DefaultMaxConnections, DefaultMaxConnectionsPerHost)
	SetProxiedLimits(DefaultProxiedConnections, DefaultProxiedConnectionsPerHost)
	t.Cleanup(func() {
		SetLimits(0, 0)
		SetAutoLimits(0, 0)
		SetProxiedLimits(0, 0)
		SetAutoProxiedLimits(0, 0)
		resetState()
	})
}

func resetState() {
	global.mu.Lock()
	global.total = 0
	global.hosts = make(map[string]int)
	global.mu.Unlock()
	proxied.mu.Lock()
	proxied.total = 0
	proxied.hosts = make(map[string]int)
	proxied.mu.Unlock()
}

func addr(s string) netip.Addr { return netip.MustParseAddr(s) }

// 两维必须互相独立：出节点的配额满了，绝不能影响国内网站/局域网这类直连 ——
// 实测（249）用户看到的"国内网站经常打不开"就是两维混在一起的结果。
func TestProxiedQuotaIsIndependent(t *testing.T) {
	reset(t)
	SetLimits(0, 0)        // 管道安全网不限，只测「到节点」这一维
	SetProxiedLimits(1, 5) // 到节点：全局 1 条

	src := addr("192.168.1.9")
	p1, err := AcquireProxied(src)
	if err != nil {
		t.Fatalf("第一条出节点连接应被允许: %v", err)
	}
	if _, err := AcquireProxied(src); !errors.Is(err, ErrProxiedTotalLimit) {
		t.Fatalf("第二条出节点连接应被拒（全局上限 1），实际 %v", err)
	}

	// 单设备维度同样生效：.9 已占 1 条，单设备限 1 时再要就被拒
	SetProxiedLimits(0, 1)
	if _, err := AcquireProxied(src); !errors.Is(err, ErrProxiedHostLimit) {
		t.Fatalf("单设备限 1 时应拒，实际 %v", err)
	}

	// 出节点满了，直连仍要能建（这正是用户感知到的"网页打得开"）
	if _, err := Acquire(src); err != nil {
		t.Fatalf("管道安全网不该受出节点配额影响: %v", err)
	}

	// 释放后又能出节点
	p1()
	p3, err := AcquireProxied(src)
	if err != nil {
		t.Fatalf("释放后应能再建出节点连接: %v", err)
	}
	p3()

	// 快照要能分别看到两维
	SetProxiedLimits(10, 5)
	snap := Snapshot()
	if snap.MaxProxied != 10 || snap.MaxProxiedPerHost != 5 {
		t.Fatalf("快照未反映出节点配额: %+v", snap)
	}
	if snap.RefusedProxiedTotal != 1 || snap.RefusedProxiedHost != 1 {
		t.Fatalf("出节点拒绝计数不对: 全局 %d、单设备 %d", snap.RefusedProxiedTotal, snap.RefusedProxiedHost)
	}
}

// 只有真正出节点的出站才吃「到节点」配额：直连（国内网站、局域网）与拒绝类都
// 不吃。两维混在一起时，用户看到的症状是「国内网站经常打不开」——
// 而那与到节点的并发毫无关系。
func TestIsNodeBoundType(t *testing.T) {
	for _, adapterType := range []C.AdapterType{C.Direct, C.Compatible, C.Reject, C.Pass, C.RejectDrop} {
		if IsNodeBoundType(adapterType) {
			t.Errorf("%s 不该算作出节点", adapterType)
		}
	}
	for _, adapterType := range []C.AdapterType{C.Selector, C.URLTest, C.Fallback, C.Vmess, C.Shadowsocks} {
		if !IsNodeBoundType(adapterType) {
			t.Errorf("%s 应算作出节点", adapterType)
		}
	}
}

func TestAcquireHostQuota(t *testing.T) {
	reset(t)
	SetLimits(0, 2) // 全局不限，单设备 2 条

	offender := addr("192.168.100.14")
	releases := make([]func(), 0, 2)
	for i := 0; i < 2; i++ {
		release, err := Acquire(offender)
		if err != nil {
			t.Fatalf("第 %d 条连接不应被拒绝: %v", i+1, err)
		}
		releases = append(releases, release)
	}

	if _, err := Acquire(offender); !errors.Is(err, ErrHostLimit) {
		t.Fatalf("超出单设备配额应拒绝，实际 %v", err)
	}
	// 其他设备不受影响
	if _, err := Acquire(addr("192.168.100.150")); err != nil {
		t.Fatalf("其他设备不应受影响: %v", err)
	}
	// 释放一个名额后又能建
	releases[0]()
	if _, err := Acquire(offender); err != nil {
		t.Fatalf("释放名额后应可建立连接: %v", err)
	}
}

func TestAcquireTotalQuota(t *testing.T) {
	reset(t)
	SetLimits(3, 0)

	for i := 0; i < 3; i++ {
		if _, err := Acquire(addr("10.0.0." + itoa(i+1))); err != nil {
			t.Fatalf("第 %d 条连接应放行: %v", i+1, err)
		}
	}
	if _, err := Acquire(addr("10.0.0.9")); !errors.Is(err, ErrTotalLimit) {
		t.Fatalf("超出全局上限应拒绝，实际 %v", err)
	}
	if s := Snapshot(); s.Total != 3 || s.RefusedTotal != 1 {
		t.Fatalf("快照不符：%+v", s)
	}
}

func TestReleaseIsIdempotent(t *testing.T) {
	reset(t)
	SetLimits(2, 0)

	release, err := Acquire(addr("10.0.0.1"))
	if err != nil {
		t.Fatalf("首个连接应放行: %v", err)
	}
	release()
	release() // 重复调用不得把计数减成负数
	release()

	if s := Snapshot(); s.Total != 0 || s.ActiveHosts != 0 {
		t.Fatalf("释放后应为 0：%+v", s)
	}
}

// 回环地址（内核自身、Web UI、健康检查）不参与限额，避免自锁。
func TestLoopbackExempt(t *testing.T) {
	reset(t)
	SetLimits(1, 1)

	for i := 0; i < 5; i++ {
		if _, err := Acquire(addr("127.0.0.1")); err != nil {
			t.Fatalf("回环地址不应被限额: %v", err)
		}
	}
	if s := Snapshot(); s.Total != 0 {
		t.Fatalf("回环连接不应计入：%+v", s)
	}
}

func TestUnlimited(t *testing.T) {
	reset(t)
	SetLimits(-1, -1)

	for i := 0; i < 100; i++ {
		if _, err := Acquire(addr("10.0.0.1")); err != nil {
			t.Fatalf("不限制时不应拒绝: %v", err)
		}
	}
}

// 显式配置必须压过自动推导（人为决策优先）。
func TestExplicitWinsOverAuto(t *testing.T) {
	reset(t)
	SetAutoLimits(2, 1)
	SetLimits(0, 0)
	if total, perHost := Limits(); total != 2 || perHost != 1 {
		t.Fatalf("无显式配置时应采用自动推导值，实际 %d/%d", total, perHost)
	}

	SetLimits(9, 7)
	if total, perHost := Limits(); total != 9 || perHost != 7 {
		t.Fatalf("显式配置应覆盖自动推导，实际 %d/%d", total, perHost)
	}

	SetLimits(0, 0)
	if total, perHost := Limits(); total != 2 || perHost != 1 {
		t.Fatalf("清除显式配置后应回落到自动推导，实际 %d/%d", total, perHost)
	}
	SetAutoLimits(0, 0)
	if total, perHost := Limits(); total != DefaultMaxConnections || perHost != DefaultMaxConnectionsPerHost {
		t.Fatalf("都未设置时应回落到内置默认，实际 %d/%d", total, perHost)
	}
}

func TestStatsAndTopHosts(t *testing.T) {
	reset(t)
	SetLimits(0, 100)

	for i := 0; i < 3; i++ {
		if _, err := Acquire(addr("10.0.0.1")); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		if _, err := Acquire(addr("10.0.0.2")); err != nil {
			t.Fatal(err)
		}
	}

	top := TopHosts(1)
	if len(top) != 1 || top[0].Host != "10.0.0.2" || top[0].Conns != 5 {
		t.Fatalf("TopHosts 结果不正确: %+v", top)
	}
	if s := Snapshot(); s.Total != 8 || s.ActiveHosts != 2 {
		t.Fatalf("快照不符：%+v", s)
	}
}

// 设备连接归零后必须从表里摘掉，否则表会随历史设备无限增长。
func TestHostEntryRemovedWhenIdle(t *testing.T) {
	reset(t)
	SetLimits(0, 100)

	var releases []func()
	for i := 0; i < 50; i++ {
		release, err := Acquire(addr("10.0.0." + itoa(i+1)))
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, release)
	}
	if s := Snapshot(); s.ActiveHosts != 50 {
		t.Fatalf("应有 50 台设备在用，实际 %d", s.ActiveHosts)
	}
	for _, release := range releases {
		release()
	}
	if s := Snapshot(); s.ActiveHosts != 0 || s.Total != 0 {
		t.Fatalf("全部释放后应清空：%+v", s)
	}
}

func TestConcurrentAcquireRelease(t *testing.T) {
	reset(t)
	SetLimits(0, 8)

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		for i := 0; i < 50; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				release, err := Acquire(addr("10.0.0.1"))
				if err != nil {
					return // 配额内拒绝是预期行为
				}
				release()
			}()
		}
	}
	wg.Wait()
	if s := Snapshot(); s.Total != 0 {
		t.Fatalf("并发结束后计数应为 0，实际 %d", s.Total)
	}
}

func itoa(v int) string {
	if v >= 10 {
		return string(rune('0'+v/10)) + string(rune('0'+v%10))
	}
	return string(rune('0' + v))
}
