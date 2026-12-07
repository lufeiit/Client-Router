package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type releaseFixture struct {
	manifest []byte
	assets   map[string][]byte
}

func TestFetchStageActivateAndRollback(t *testing.T) {
	fixtures := map[string]releaseFixture{
		"v1": buildFixture(t, "v1", map[string][]byte{
			"bin/lfrouterd":    []byte("routerd-v1"),
			"bin/mihomo-lfexp": []byte("mihomo-v1"),
		}),
		"v2": buildFixture(t, "v2", map[string][]byte{
			"bin/lfrouterd":    []byte("routerd-v2"),
			"bin/mihomo-lfexp": []byte("mihomo-v2"),
		}),
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		for version, fixture := range fixtures {
			if request.URL.Path == "/"+version+"/manifest.json" {
				_, _ = writer.Write(fixture.manifest)
				return
			}
			for path, content := range fixture.assets {
				if request.URL.Path == "/"+version+"/"+path {
					_, _ = writer.Write(content)
					return
				}
			}
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()
	prefix := filepath.Join(t.TempDir(), "router-lfexp")
	ctx := context.Background()

	v1, err := Fetch(ctx, server.URL+"/v1/manifest.json", server.Client())
	if err != nil {
		t.Fatalf("Fetch(v1) error = %v", err)
	}
	if _, err := Stage(ctx, v1, prefix, server.Client()); err != nil {
		t.Fatalf("Stage(v1) error = %v", err)
	}
	if err := Activate(prefix, "v1", func(path string) error {
		if _, err := os.Stat(filepath.Join(path, "bin", "lfrouterd")); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("Activate(v1) error = %v", err)
	}

	v2, err := Fetch(ctx, server.URL+"/v2/manifest.json", server.Client())
	if err != nil {
		t.Fatalf("Fetch(v2) error = %v", err)
	}
	if _, err := Stage(ctx, v2, prefix, server.Client()); err != nil {
		t.Fatalf("Stage(v2) error = %v", err)
	}
	if err := Activate(prefix, "v2", func(string) error { return errors.New("candidate failed") }); err == nil {
		t.Fatal("Activate(v2) succeeded despite a failing health check")
	}
	if target := readTarget(t, filepath.Join(prefix, "current")); target != filepath.Join("releases", "v1") {
		t.Fatalf("current target = %q, want releases/v1", target)
	}
	if err := Activate(prefix, "v2", nil); err != nil {
		t.Fatalf("Activate(v2) error = %v", err)
	}
	if err := Rollback(prefix); err != nil {
		t.Fatalf("Rollback() error = %v", err)
	}
	if target := readTarget(t, filepath.Join(prefix, "current")); target != filepath.Join("releases", "v1") {
		t.Fatalf("rolled-back target = %q, want releases/v1", target)
	}
}

// TestFirstActivateHealthFailureClearsCurrent 锁住首次激活的失败语义：没有旧版本可
// 回退时必须回到「未激活」状态，不能把没通过健康检查的候选留在 current，否则下次启动
// 会选中它，而 previous 不存在又导致 --rollback 失灵。
func TestFirstActivateHealthFailureClearsCurrent(t *testing.T) {
	prefix := filepath.Join(t.TempDir(), "router-lfexp")
	if err := os.MkdirAll(filepath.Join(prefix, "releases", "v1"), 0o755); err != nil {
		t.Fatalf("prepare staged release: %v", err)
	}

	if err := Activate(prefix, "v1", func(string) error { return errors.New("candidate failed") }); err == nil {
		t.Fatal("Activate succeeded despite a failing health check")
	}
	if _, err := os.Lstat(filepath.Join(prefix, "current")); !os.IsNotExist(err) {
		t.Fatalf("current must be cleared after a first activation failure (err = %v)", err)
	}
	if _, err := os.Lstat(filepath.Join(prefix, "previous")); !os.IsNotExist(err) {
		t.Fatalf("previous must not be fabricated for a first activation (err = %v)", err)
	}
	if err := Rollback(prefix); !errors.Is(err, ErrRollbackMissing) {
		t.Fatalf("Rollback error = %v, want ErrRollbackMissing", err)
	}
}

func TestFetchValidatesManifestStructure(t *testing.T) {
	digest1 := sha256.Sum256([]byte("test1"))
	digest2 := sha256.Sum256([]byte("test2"))
	manifest := `{"version":"0.1.0","assets":[{"path":"bin/lfrouterd","url":"lfrouterd","sha256":"` + hex.EncodeToString(digest1[:]) + `","mode":"0700"},{"path":"bin/mihomo-lfexp","url":"mihomo","sha256":"` + hex.EncodeToString(digest2[:]) + `","mode":"0700"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(manifest))
	}))
	defer server.Close()
	release, err := Fetch(context.Background(), server.URL+"/manifest.json", nil)
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if release.Manifest.Version != "0.1.0" {
		t.Fatalf("release.Manifest.Version = %q, want 0.1.0", release.Manifest.Version)
	}
}

// TestFetchRejectsHTTPWhenHTTPSRequired 验证 REQUIRE_HTTPS 开关：开启后 http
// 清单一律拒绝（面板/升级地址迁移 https 后打开该开关）。
func TestFetchRejectsHTTPWhenHTTPSRequired(t *testing.T) {
	fixture := buildFixture(t, "v1", map[string][]byte{
		"bin/lfrouterd":    []byte("routerd"),
		"bin/mihomo-lfexp": []byte("mihomo"),
	})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write(fixture.manifest)
	}))
	defer server.Close()
	SetRequireHTTPS(true)
	t.Cleanup(func() { SetRequireHTTPS(false) })
	if _, err := Fetch(context.Background(), server.URL+"/manifest.json", server.Client()); !errors.Is(err, ErrHTTPSRequired) {
		t.Fatalf("Fetch(http) error = %v, want ErrHTTPSRequired", err)
	}
}

func TestStageRejectsAssetChecksumMismatch(t *testing.T) {
	fixture := buildFixture(t, "v1", map[string][]byte{
		"bin/lfrouterd":    []byte("routerd"),
		"bin/mihomo-lfexp": []byte("mihomo"),
	})
	fixture.assets["bin/lfrouterd"] = []byte("tampered")
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/manifest.json" {
			_, _ = writer.Write(fixture.manifest)
			return
		}
		for path, content := range fixture.assets {
			if request.URL.Path == "/"+path {
				_, _ = writer.Write(content)
				return
			}
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()
	release, err := Fetch(context.Background(), server.URL+"/manifest.json", server.Client())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if _, err := Stage(context.Background(), release, filepath.Join(t.TempDir(), "router-lfexp"), server.Client()); err == nil {
		t.Fatal("Stage() accepted a bad asset checksum")
	}
}

func TestReleaseOperationsRejectProtectedPrefix(t *testing.T) {
	if _, err := Stage(context.Background(), Release{}, "/", nil); err == nil {
		t.Fatal("Stage() accepted root release prefix")
	}
	if err := Activate("/", "v1", nil); err == nil {
		t.Fatal("Activate() accepted root release prefix")
	}
	if err := Rollback("/"); err == nil {
		t.Fatal("Rollback() accepted root release prefix")
	}
}

func buildFixture(t *testing.T, version string, assets map[string][]byte) releaseFixture {
	t.Helper()
	manifest := Manifest{Version: version}
	for path, content := range assets {
		digest := sha256.Sum256(content)
		manifest.Assets = append(manifest.Assets, Asset{
			Path:   path,
			URL:    path,
			SHA256: hex.EncodeToString(digest[:]),
			Mode:   "0700",
		})
	}
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	return releaseFixture{manifest: encoded, assets: assets}
}

func readTarget(t *testing.T, path string) string {
	t.Helper()
	target, err := os.Readlink(path)
	if err != nil {
		t.Fatalf("Readlink(%q) error = %v", path, err)
	}
	return target
}
