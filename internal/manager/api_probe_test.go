package manager

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"router-lfexp/internal/state"
	"router-lfexp/internal/v2board"
)

// API 地址测活（2026-10-29，与 FlClash main/ios 两个分支同一套设计）：
// 现网取证里 154.219.117.160 的 18181/18182 从面板机和本机都是 TCP 连得上、HTTP 永不
// 应答；不测活就要在它上面吃满整个 client 超时才轮到下一个地址，登录转圈十几秒就是这么
// 来的。这几条测试守的是三件事：通的排前面、不通的只垫后不删、以及缓存别把过期/不适用
// 的测量当成刚测过。

func TestOrderAPISitesByLatency(t *testing.T) {
	const (
		a = "http://1.2.3.4:18181/lufei"
		b = "http://5.6.7.8:18182/lufei"
		c = "https://panel.example.test/lufei"
	)
	cases := []struct {
		name    string
		bases   []string
		latency map[string]int
		want    []string
	}{
		{
			name:    "通的按延迟升序",
			bases:   []string{a, b, c},
			latency: map[string]int{a: 900, b: 120, c: 400},
			want:    []string{b, c, a},
		},
		{
			name:    "不通的垫到最后、保持它们原有先后",
			bases:   []string{a, b, c},
			latency: map[string]int{a: 300, b: -1, c: -1},
			want:    []string{a, b, c},
		},
		{
			name:    "全都不通等于没测：原顺序、一个都不删",
			bases:   []string{c, a, b},
			latency: map[string]int{c: -1, a: -1, b: -1},
			want:    []string{c, a, b},
		},
		{
			name:    "没测过的排在通的之后、不通的之前（纯兜底）",
			bases:   []string{a, b, c},
			latency: map[string]int{a: 800, c: 100},
			want:    []string{c, a, b},
		},
		{
			name:    "延迟相同取先出现的",
			bases:   []string{c, b, a},
			latency: map[string]int{a: 100, b: 100, c: 100},
			want:    []string{c, b, a},
		},
		{
			name:    "列表里重复的地址只出现一次",
			bases:   []string{a, b, a},
			latency: map[string]int{a: 50, b: 10},
			want:    []string{b, a},
		},
		{name: "空列表原样返回", bases: nil, latency: map[string]int{}, want: []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := orderAPISitesByLatency(tc.bases, tc.latency)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestAPIProbeFresh(t *testing.T) {
	now := time.Date(2026, 10, 29, 4, 0, 0, 0, time.UTC)
	fresh := now.Add(-30 * time.Second)
	stale := now.Add(-61 * time.Second)
	ms := map[string]int{"a": 1, "b": 2}
	cases := []struct {
		name        string
		cachedBases []string
		cachedMS    map[string]int
		cachedAt    time.Time
		bases       []string
		want        bool
	}{
		{name: "没测过（没有 map）", cachedBases: nil, cachedMS: nil, cachedAt: fresh, bases: []string{"a", "b"}, want: false},
		{name: "没时间戳", cachedBases: []string{"a", "b"}, cachedMS: ms, cachedAt: time.Time{}, bases: []string{"a", "b"}, want: false},
		{name: "30s 内同一批", cachedBases: []string{"a", "b"}, cachedMS: ms, cachedAt: fresh, bases: []string{"a", "b"}, want: true},
		{name: "同一批只是顺序不同（登录刚把它挪到最前）", cachedBases: []string{"a", "b"}, cachedMS: ms, cachedAt: fresh, bases: []string{"b", "a"}, want: true},
		{name: "多一个地址（远程换了列表）", cachedBases: []string{"a", "b"}, cachedMS: ms, cachedAt: fresh, bases: []string{"a", "b", "c"}, want: false},
		{name: "少一个地址", cachedBases: []string{"a", "b"}, cachedMS: ms, cachedAt: fresh, bases: []string{"a"}, want: false},
		{name: "换了别的地址", cachedBases: []string{"a", "b"}, cachedMS: ms, cachedAt: fresh, bases: []string{"a", "c"}, want: false},
		{name: "超过 60s", cachedBases: []string{"a", "b"}, cachedMS: ms, cachedAt: stale, bases: []string{"a", "b"}, want: false},
		{name: "空列表不算测过", cachedBases: []string{"a", "b"}, cachedMS: ms, cachedAt: fresh, bases: nil, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := apiProbeFresh(tc.cachedBases, tc.cachedMS, tc.cachedAt, tc.bases, now); got != tc.want {
				t.Fatalf("apiProbeFresh() = %v, want %v", got, tc.want)
			}
		})
	}
}

func newProbeTestManager(t *testing.T) *Manager {
	t.Helper()
	store, err := state.Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatalf("state.Open: %v", err)
	}
	manager, err := New(store, &v2board.Client{Version: "1.0.0"}, RuntimeOptions{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return manager
}

func TestProbeAPISitesOrdersReachableFirstAndReusesMeasurement(t *testing.T) {
	var fastHits, slowHits int
	fast := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fastHits++
		if request.URL.Path != "/lufei"+v2board.APIProbePath {
			http.NotFound(writer, request)
			return
		}
		_, _ = writer.Write([]byte(`{"data":{"ios_version":"1.0.5"}}`))
	}))
	defer fast.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		slowHits++
		if request.URL.Path != "/lufei"+v2board.APIProbePath {
			http.NotFound(writer, request)
			return
		}
		select {
		case <-request.Context().Done():
		case <-time.After(250 * time.Millisecond):
		}
		_, _ = writer.Write([]byte(`{"data":{"ios_version":"1.0.5"}}`))
	}))
	defer slow.Close()

	manager := newProbeTestManager(t)
	dead := "http://127.0.0.1:1" // 没人听的端口：立刻 refused，判为不通

	// 故意把不通的放在第一位：这正是「登录记住的地址在前」那种列表的坏处
	got := manager.probeAPISites(context.Background(), []string{dead, slow.URL + "/lufei", fast.URL + "/lufei"}, "", state.SiteState{})
	want := []string{fast.URL + "/lufei", slow.URL + "/lufei", dead}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v（通的排前面、不通的垫后）", got, want)
		}
	}
	if fastHits != 1 || slowHits != 1 {
		t.Fatalf("第一轮每个地址该只探一次：fast=%d slow=%d", fastHits, slowHits)
	}

	// 60s 内同一批地址：直接用上一轮测量，一次网络都不打
	if again := manager.probeAPISites(context.Background(), []string{slow.URL + "/lufei", fast.URL + "/lufei", dead}, "", state.SiteState{}); len(again) != 3 || again[0] != want[0] {
		t.Fatalf("复用缓存后仍应按延迟排：%v", again)
	}
	if fastHits != 1 || slowHits != 1 {
		t.Fatalf("复用缓存时不该再打网络：fast=%d slow=%d", fastHits, slowHits)
	}

	// 多一个没测过的地址（集合不一样）：必须重测，不能沿用旧测量
	extra := "http://127.0.0.1:2"
	if out := manager.probeAPISites(context.Background(), []string{fast.URL + "/lufei", slow.URL + "/lufei", dead, extra}, "", state.SiteState{}); len(out) != 4 || out[3] != extra {
		t.Fatalf("新集合应按原样返回四个地址、不通的垫后：%v", out)
	}
	if fastHits != 2 || slowHits != 2 {
		t.Fatalf("集合变了就该重测（旧测量不适用）：fast=%d slow=%d", fastHits, slowHits)
	}
}

// hangingRoundTripper 无视 context 与 client 超时，睡够再回。用它来把「整轮硬上限」这条
// 兜底路径压出来：正常情况下每个探活都被 3s 的 client 超时管住，4.5s 的整轮上限根本轮不到
// 它出手——但 Transport 是我们自己塞进去的东西，真出这类状况时不能卡死不返回。
type hangingRoundTripper struct {
	delay time.Duration
}

func (rt hangingRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	time.Sleep(rt.delay)
	return nil, context.DeadlineExceeded
}

func TestProbeAPISitesAbandonsRoundOnOverallCap(t *testing.T) {
	store, err := state.Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatalf("state.Open: %v", err)
	}
	client := &v2board.Client{
		Version:    "1.0.0",
		HTTPClient: &http.Client{Transport: hangingRoundTripper{delay: 6 * time.Second}, Timeout: 15 * time.Second},
	}
	manager, err := New(store, client, RuntimeOptions{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	bases := []string{"http://hang-a.test/lufei", "http://hang-b.test/lufei"}
	start := time.Now()
	got := manager.probeAPISites(context.Background(), bases, "", state.SiteState{})
	elapsed := time.Since(start)

	if len(got) != 2 || got[0] != bases[0] || got[1] != bases[1] {
		t.Fatalf("整轮超时该按原顺序返回：%v", got)
	}
	if elapsed < 3*time.Second || elapsed > 6*time.Second {
		t.Fatalf("整轮超时不该比今天更慢：耗时 %v", elapsed)
	}
	manager.apiProbeMu.Lock()
	defer manager.apiProbeMu.Unlock()
	if !manager.apiProbeAt.IsZero() {
		t.Fatal("作废的这轮不该被记成测量（否则下一次还以为刚测过、继续沿用）")
	}
}
