package manager

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"router-lfexp/internal/controller"
	"router-lfexp/internal/state"
	"router-lfexp/internal/v2board"
)

func TestLoginContinuesAfterFirstSiteSubscriptionFailure(t *testing.T) {
	const subscriptionKey = "0123456789abcdef0123456789abcdef"
	plain := []byte("proxies:\n  - name: LFExp\n    type: lfexp\n")
	var firstLogin, firstSubscribe, secondLogin, secondSubscribe bool

	first := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/passport/auth/login":
			firstLogin = true
			_, _ = writer.Write([]byte(`{"data":{"auth_data":"first-auth"}}`))
		case "/user/getSubscribe":
			firstSubscribe = true
			writer.WriteHeader(http.StatusBadGateway)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer first.Close()

	var second *httptest.Server
	second = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/passport/auth/login":
			secondLogin = true
			_, _ = writer.Write([]byte(`{"data":{"auth_data":"second-auth"}}`))
		case "/user/getSubscribe":
			secondSubscribe = true
			_, _ = writer.Write([]byte(`{"data":{"subscribe_url":"` + second.URL + `/subscription","subscribe_encrypt_key":"` + subscriptionKey + `"}}`))
		case "/subscription":
			iv := request.Header.Get("X-IV")
			writer.Header().Set("X-Encrypted", "1")
			writer.Header().Set("X-Content-Sha", testSHAPrefix(plain))
			_, _ = writer.Write(testEncryptSubscription(t, plain, iv, subscriptionKey))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer second.Close()

	store, err := state.Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatal(err)
	}
	current, err := store.LoadOrInit()
	if err != nil {
		t.Fatal(err)
	}
	current.Site = state.SiteState{APISites: []string{first.URL, second.URL}, SiteName: "Test"}
	if err := store.Save(current); err != nil {
		t.Fatal(err)
	}
	manager, err := New(store, &v2board.Client{HTTPClient: second.Client(), Version: "1.0.0"}, RuntimeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Login(context.Background(), "router@example.test", "password", nil); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	// 登录只做认证：第一个站点成功即返回，不做订阅下载、不再尝试第二站点。
	if !firstLogin || firstSubscribe || secondLogin || secondSubscribe {
		t.Fatalf("login requests first_login=%v first_subscribe=%v second_login=%v second_subscribe=%v", firstLogin, firstSubscribe, secondLogin, secondSubscribe)
	}
	if manager.current.Auth.AuthData != "first-auth" {
		t.Fatalf("current auth = %#v", manager.current.Auth)
	}
	// 订阅下载由登录后的 RefreshSubscription 完成：跳过订阅失败的站点并用
	// 下一个可用站点拉取（后台完成，不阻塞登录返回）。
	firstSubscribe, secondLogin, secondSubscribe = false, false, false
	if err := manager.RefreshSubscription(context.Background()); err != nil {
		t.Fatalf("RefreshSubscription() error = %v", err)
	}
	if !firstSubscribe || !secondSubscribe {
		t.Fatalf("refresh requests first_subscribe=%v second_subscribe=%v", firstSubscribe, secondSubscribe)
	}
	if manager.current.Subscription.Ciphertext == "" || manager.current.Site.APISites[0] != second.URL {
		t.Fatalf("current state = %#v", manager.current)
	}
}

func testEncryptSubscription(t *testing.T, plain []byte, iv, key string) []byte {
	t.Helper()
	block, err := aes.NewCipher([]byte(key)[:32])
	if err != nil {
		t.Fatal(err)
	}
	padding := aes.BlockSize - len(plain)%aes.BlockSize
	ciphertext := make([]byte, len(plain)+padding)
	copy(ciphertext, plain)
	for index := len(plain); index < len(ciphertext); index++ {
		ciphertext[index] = byte(padding)
	}
	ivBytes := make([]byte, aes.BlockSize)
	copy(ivBytes, []byte(iv))
	cipher.NewCBCEncrypter(block, ivBytes).CryptBlocks(ciphertext, ciphertext)
	return []byte(base64.StdEncoding.EncodeToString(ciphertext))
}

func testSHAPrefix(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])[:16]
}

func TestMemoryTuningClampsToSafeBounds(t *testing.T) {
	store, err := state.Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := New(store, &v2board.Client{Version: "1.0.0"}, RuntimeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// 过低值被钳制到安全下限（不能影响运行）。
	applied, err := mgr.SetMemoryTuning(MemoryTuning{
		CoreMemLimitMB: 1,
		CoreGOGC:       5,
		WebMemLimitMB:  1,
		WebGOGC:        5,
	})
	if err != nil {
		t.Fatalf("SetMemoryTuning() error = %v", err)
	}
	if applied.CoreMemLimitMB != minCoreMemMB || applied.CoreGOGC != minGOGC ||
		applied.WebMemLimitMB != minWebMemMB || applied.WebGOGC != minGOGC {
		t.Fatalf("low values not clamped: %+v", applied)
	}
	// 过高值被钳制到安全上限。
	applied, err = mgr.SetMemoryTuning(MemoryTuning{
		CoreMemLimitMB: 99999,
		CoreGOGC:       9999,
		WebMemLimitMB:  99999,
		WebGOGC:        9999,
	})
	if err != nil {
		t.Fatalf("SetMemoryTuning() error = %v", err)
	}
	if applied.CoreMemLimitMB != maxCoreMemMB || applied.CoreGOGC != maxGOGC ||
		applied.WebMemLimitMB != maxWebMemMB || applied.WebGOGC != maxGOGC {
		t.Fatalf("high values not clamped: %+v", applied)
	}
	// 零值表示清除覆盖（回到默认），保持不变。
	applied, err = mgr.SetMemoryTuning(MemoryTuning{})
	if err != nil {
		t.Fatalf("SetMemoryTuning() error = %v", err)
	}
	if applied != (MemoryTuning{}) {
		t.Fatalf("zero tuning not preserved: %+v", applied)
	}
	// 持久化：重新打开 store 仍能读到。
	reopened, err := state.Open(store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	mgr2, err := New(reopened, &v2board.Client{Version: "1.0.0"}, RuntimeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if mgr2.MemoryTuning() != (MemoryTuning{}) {
		t.Fatalf("persisted tuning mismatch: %+v", mgr2.MemoryTuning())
	}
}

func TestGeoModePersistsAndRejectsInvalid(t *testing.T) {
	store, err := state.Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := New(store, &v2board.Client{Version: "1.0.0"}, RuntimeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if mgr.GeoMode() != GeoModeLite {
		t.Fatalf("default GeoMode = %q, want lite", mgr.GeoMode())
	}
	// Empty (never set) also resolves to lite.
	if urls := geoURLsForMode(""); urls["mmdb"] == "" || urls["geosite"] == "" {
		t.Fatalf("default geo URLs incomplete: %#v", urls)
	}
	if err := mgr.SetGeoMode("lite"); err != nil {
		t.Fatalf("SetGeoMode(lite) error = %v", err)
	}
	if mgr.GeoMode() != GeoModeLite {
		t.Fatalf("GeoMode = %q, want lite", mgr.GeoMode())
	}
	// Explicit full is persisted as full (distinct from default lite).
	if err := mgr.SetGeoMode("full"); err != nil {
		t.Fatalf("SetGeoMode(full) error = %v", err)
	}
	if mgr.GeoMode() != GeoModeFull {
		t.Fatalf("GeoMode = %q, want full after explicit choice", mgr.GeoMode())
	}
	if err := mgr.SetGeoMode("lite"); err != nil {
		t.Fatalf("SetGeoMode(lite) error = %v", err)
	}
	// Invalid mode rejected.
	if err := mgr.SetGeoMode("huge"); err == nil {
		t.Fatal("SetGeoMode(huge) accepted invalid mode")
	}
	// URL selection: lite overrides, full returns nil.
	if urls := geoURLsForMode(GeoModeLite); urls["mmdb"] == "" || urls["geosite"] == "" {
		t.Fatalf("lite geo URLs incomplete: %#v", urls)
	}
	if urls := geoURLsForMode(GeoModeFull); urls != nil {
		t.Fatalf("full geo URLs = %#v, want nil", urls)
	}
	// Persisted across reopen (last set = lite).
	reopened, err := state.Open(store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	mgr2, err := New(reopened, &v2board.Client{Version: "1.0.0"}, RuntimeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if mgr2.GeoMode() != GeoModeLite {
		t.Fatalf("persisted GeoMode = %q, want lite", mgr2.GeoMode())
	}
	// Full stays persisted across reopen after explicit choice.
	if err := mgr2.SetGeoMode("full"); err != nil {
		t.Fatalf("SetGeoMode(full) error = %v", err)
	}
	reopened2, err := state.Open(store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	mgr3, err := New(reopened2, &v2board.Client{Version: "1.0.0"}, RuntimeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if mgr3.GeoMode() != GeoModeFull {
		t.Fatalf("persisted GeoMode = %q, want full", mgr3.GeoMode())
	}
}

// TestSetProxyClosesGroupConnectionsUnlessDisabled covers the two branches of
// the "close stale connections on switch" preference: by default a node switch
// also closes that group's established connections, and turning it off leaves
// connections untouched. The group name must travel to the core verbatim, since
// the core matches it against the connection's chain.
func TestSetProxyClosesGroupConnectionsUnlessDisabled(t *testing.T) {
	var mu sync.Mutex
	var puts, deletes []string
	core := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mu.Lock()
		switch {
		case request.Method == http.MethodPut && strings.HasPrefix(request.URL.Path, "/proxies/"):
			puts = append(puts, request.URL.Path)
		case request.Method == http.MethodDelete && request.URL.Path == "/connections":
			deletes = append(deletes, request.URL.RawQuery)
		default:
			mu.Unlock()
			http.NotFound(writer, request)
			return
		}
		mu.Unlock()
		if request.Method == http.MethodDelete {
			_, _ = writer.Write([]byte(`{"closed":3,"group":"Telegram"}`))
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer core.Close()

	store, err := state.Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := New(store, &v2board.Client{Version: "1.0.0"}, RuntimeOptions{
		Controller: &controller.Client{
			Address: strings.TrimPrefix(core.URL, "http://"),
			Secret:  "test-secret",
			HTTP:    core.Client(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Fresh state file: the default is on.
	if !mgr.CloseStaleOnSwitch() {
		t.Fatal("fresh state resolved to off, want on")
	}
	if err := mgr.SetProxy(context.Background(), "Telegram", "HK 02"); err != nil {
		t.Fatalf("SetProxy error = %v", err)
	}
	mu.Lock()
	gotPuts, gotDeletes := append([]string(nil), puts...), append([]string(nil), deletes...)
	mu.Unlock()
	if len(gotPuts) != 1 || gotPuts[0] != "/proxies/Telegram" {
		t.Fatalf("puts = %v, want [/proxies/Telegram]", gotPuts)
	}
	if len(gotDeletes) != 1 || !strings.Contains(gotDeletes[0], "group=Telegram") {
		t.Fatalf("deletes = %v, want one group=Telegram request", gotDeletes)
	}

	// Turning the preference off must stop the second round trip entirely.
	if err := mgr.SetCloseStaleOnSwitch(false); err != nil {
		t.Fatalf("SetCloseStaleOnSwitch(false) error = %v", err)
	}
	if err := mgr.SetProxy(context.Background(), "Telegram", "HK 12"); err != nil {
		t.Fatalf("SetProxy error = %v", err)
	}
	mu.Lock()
	gotPuts, gotDeletes = append([]string(nil), puts...), append([]string(nil), deletes...)
	mu.Unlock()
	if len(gotPuts) != 2 {
		t.Fatalf("puts = %v, want two switches", gotPuts)
	}
	if len(gotDeletes) != 1 {
		t.Fatalf("deletes = %v, want no extra close after disabling", gotDeletes)
	}

	// The choice survives a reopen.
	reopened, err := state.Open(store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := New(reopened, &v2board.Client{Version: "1.0.0"}, RuntimeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CloseStaleOnSwitch() {
		t.Fatal("disabled preference did not persist across reopen")
	}
}

// TestSessionShareReadsAndUpdatesCoreQuota 覆盖 Web 开关背后的链路：
// 读 /mem 里的 lfexp.share、写 /mem/share-limit。
//
// 关键不变量：**开关动作不得顺手重置长上传保护阈值**。内核把缺省字段当成
// "保持原值"，所以请求体里就不能出现 up-limit —— 一旦带上（哪怕是等价的值），
// 以后内核改了语义就会静默把保护关掉。
func TestSessionShareReadsAndUpdatesCoreQuota(t *testing.T) {
	var mu sync.Mutex
	var posts []string
	core := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodGet && request.URL.Path == "/mem":
			// 真实 /mem 是嵌套快照，这里保留同样的层级，防止解析路径写错还能过测试。
			_, _ = writer.Write([]byte(`{"memguard":{"level":"normal"},"lfexp":{"live":12,"share":{"limit":2,"up-limit":4194304,"get-new":7}}}`))
		case request.Method == http.MethodPost && request.URL.Path == "/mem/share-limit":
			body, _ := io.ReadAll(request.Body)
			mu.Lock()
			posts = append(posts, string(body))
			mu.Unlock()
			// 内核回的是完整 ShareStats，up-limit 不在请求里也不会被清零。
			_, _ = writer.Write([]byte(`{"limit":0,"up-limit":4194304}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer core.Close()

	store, err := state.Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := New(store, &v2board.Client{Version: "1.0.0"}, RuntimeOptions{
		Controller: &controller.Client{
			Address: strings.TrimPrefix(core.URL, "http://"),
			Secret:  "test-secret",
			HTTP:    core.Client(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	before, err := mgr.SessionShare(ctx)
	if err != nil {
		t.Fatalf("SessionShare error = %v", err)
	}
	if before.Limit != 2 || before.UpLimit != 4194304 {
		t.Fatalf("SessionShare = %+v, want limit 2 / up-limit 4194304", before)
	}

	after, err := mgr.SetSessionShareLimit(ctx, 0)
	if err != nil {
		t.Fatalf("SetSessionShareLimit error = %v", err)
	}
	if after.Limit != 0 {
		t.Fatalf("limit after disable = %d, want 0", after.Limit)
	}
	if after.UpLimit != 4194304 {
		t.Fatalf("up-limit after disable = %d, want it preserved", after.UpLimit)
	}

	mu.Lock()
	got := append([]string(nil), posts...)
	mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("POST count = %d, want 1 (%v)", len(got), got)
	}
	if !strings.Contains(got[0], `"limit":0`) {
		t.Fatalf("POST body = %s, want limit 0", got[0])
	}
	if strings.Contains(got[0], "up-limit") {
		t.Fatalf("POST body = %s must not carry up-limit (would reset the upload guard)", got[0])
	}
}
