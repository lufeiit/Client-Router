package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

type mirrorTestTunnel struct {
	P.Tunnel
	callback *utils.Callback[P.RuleProvider]
}

func (m mirrorTestTunnel) RuleUpdateCallback() *utils.Callback[P.RuleProvider] { return m.callback }

// TestRuleProviderMirrors 覆盖 HTTP 规则集的主备切换：
// 主入口 503 / 主入口 200 但内容无效 → 用备用；主入口恢复 → 立刻回到主；
// 全部失败 → 保留已有规则与缓存文件。
func TestRuleProviderMirrors(t *testing.T) {
	oldTunnel := tunnel
	SetTunnel(mirrorTestTunnel{callback: utils.NewCallback[P.RuleProvider]()})
	t.Cleanup(func() { SetTunnel(oldTunnel) })
	var primaryMode, backupHits, backupDown int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch atomic.LoadInt32(&primaryMode) {
		case 0:
			http.Error(w, "unavailable", http.StatusBadGateway)
		case 1:
			fmt.Fprintln(w, "<html>not a ruleset</html>")
		default:
			fmt.Fprintln(w, "payload:\n  - +.primary.example")
		}
	}))
	defer primary.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&backupHits, 1)
		// 备用入口只换协议/主机/端口，路径与查询参数必须沿用主 URL。
		if r.URL.Path != "/rules/example.yaml" || r.URL.Query().Get("version") != "2" {
			http.Error(w, "wrong URL", http.StatusBadRequest)
			return
		}
		if atomic.LoadInt32(&backupDown) == 1 {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "payload:\n  - +.backup.example")
	}))
	defer backup.Close()
	oldHome := C.Path.HomeDir()
	home := t.TempDir()
	C.SetHomeDir(home)
	t.Cleanup(func() { C.SetHomeDir(oldHome) })
	p, err := ParseRuleProvider("test", map[string]any{
		"type": "http", "behavior": "domain", "format": "yaml",
		"url": primary.URL + "/rules/example.yaml?version=2", "path": "rules/example.yaml",
		"mirrors": []any{backup.URL},
	}, nil, func(string) resource.BundleFile { return nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.(*RuleSetProvider).Close() })
	for _, mode := range []int32{0, 1} {
		atomic.StoreInt32(&primaryMode, mode)
		if err := p.Update(); err != nil || p.Count() != 1 {
			t.Fatalf("fallback for mode %d: count=%d err=%v", mode, p.Count(), err)
		}
	}
	atomic.StoreInt32(&primaryMode, 2)
	if err := p.Update(); err != nil || atomic.LoadInt32(&backupHits) != 2 {
		t.Fatalf("primary recovery: hits=%d err=%v", backupHits, err)
	}
	atomic.StoreInt32(&primaryMode, 0)
	atomic.StoreInt32(&backupDown, 1)
	if err := p.Update(); err == nil || p.Count() != 1 {
		t.Fatalf("all failed: count=%d err=%v", p.Count(), err)
	}
	b, err := os.ReadFile(filepath.Join(home, "rules/example.yaml"))
	if err != nil || string(b) != "payload:\n  - +.primary.example\n" {
		t.Fatalf("cache altered: %q err=%v", b, err)
	}
}
