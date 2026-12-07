package trust

import (
	"bytes"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPoolToleratesMissingDirectoryAndGarbagePEM(t *testing.T) {
	// 目录不存在：只回退系统根，不报错（LF.PEM 在 https 迁移前尚未部署）。
	if _, err := Pool("/nonexistent/router-lfexp-certs"); err != nil {
		t.Fatalf("Pool(missing dir) = %v, want nil", err)
	}
	// 目录里有非证书文件：AppendCertsFromPEM 静默跳过，不拖垮信任池。
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/LF.PEM", []byte("not a certificate"), 0o600); err != nil {
		t.Fatalf("write LF.PEM: %v", err)
	}
	if err := os.WriteFile(dir+"/notes.txt", []byte("ignored extension"), 0o600); err != nil {
		t.Fatalf("write notes.txt: %v", err)
	}
	if _, err := Pool(dir); err != nil {
		t.Fatalf("Pool(garbage pem) = %v, want nil", err)
	}
}

func TestClientRequiresPositiveTimeout(t *testing.T) {
	if _, err := Client(t.TempDir(), 0); err == nil {
		t.Fatal("Client(timeout=0) = nil error, want error")
	}
	client, err := Client(t.TempDir(), time.Second)
	if err != nil {
		t.Fatalf("Client(1s) = %v, want nil", err)
	}
	if client.Timeout != time.Second {
		t.Fatalf("client.Timeout = %v, want 1s", client.Timeout)
	}
}

// RefreshBundle 的行为直接决定「换根能不能落到已部署的设备」，四态都要钉住。
func TestRefreshBundle(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "ca", "LF.PEM"))
	if err != nil {
		t.Fatalf("read bundled CA bundle: %v", err)
	}
	if !x509.NewCertPool().AppendCertsFromPEM(data) {
		t.Fatalf("bundled LF.PEM parses no certificate")
	}
	root := t.TempDir()
	source := filepath.Join(root, "LF.PEM.src")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}
	certDir := filepath.Join(root, "certs")

	// 1) 老包没带这份文件：什么都不做，也不创建证书目录。
	changed, err := RefreshBundle(filepath.Join(root, "missing-dir"), filepath.Join(root, "nope.pem"))
	if err != nil || changed {
		t.Fatalf("missing source must be a no-op, got changed=%v err=%v", changed, err)
	}
	if _, err := os.Stat(filepath.Join(root, "missing-dir")); !os.IsNotExist(err) {
		t.Fatalf("missing source must not create the certificate directory: %v", err)
	}

	// 2) 首次安装：落地 0600 且内容一致。
	changed, err = RefreshBundle(certDir, source)
	if err != nil || !changed {
		t.Fatalf("first install must write the bundle, got changed=%v err=%v", changed, err)
	}
	info, err := os.Stat(filepath.Join(certDir, "LF.PEM"))
	if err != nil {
		t.Fatalf("stat installed bundle: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("installed bundle mode = %o, want 600", info.Mode().Perm())
	}

	// 3) 内容相同：不写盘（避免每次启动都动文件）。
	changed, err = RefreshBundle(certDir, source)
	if err != nil || changed {
		t.Fatalf("identical bundle must not rewrite, got changed=%v err=%v", changed, err)
	}

	// 4) 换根/加根（源变了）：覆盖为新内容。
	if err := os.WriteFile(source, append(append([]byte{}, data...), 10), 0o600); err != nil {
		t.Fatalf("write rotated source: %v", err)
	}
	changed, err = RefreshBundle(certDir, source)
	if err != nil || !changed {
		t.Fatalf("rotated bundle must be installed, got changed=%v err=%v", changed, err)
	}
	installed, err := os.ReadFile(filepath.Join(certDir, "LF.PEM"))
	if err != nil || !bytes.Equal(installed, append(append([]byte{}, data...), 10)) {
		t.Fatalf("installed bundle differs from rotated source (err=%v)", err)
	}

	// 5) 坏 bundle：报错，且不能把旧的正确信任包毁掉。
	broken := filepath.Join(root, "broken.pem")
	if err := os.WriteFile(broken, []byte("not a certificate"), 0o600); err != nil {
		t.Fatalf("write broken bundle: %v", err)
	}
	if _, err := RefreshBundle(certDir, broken); err == nil {
		t.Fatalf("unparsable bundle must fail")
	}
	if after, err := os.ReadFile(filepath.Join(certDir, "LF.PEM")); err != nil || !bytes.Equal(after, append(append([]byte{}, data...), 10)) {
		t.Fatalf("broken bundle must leave the installed bundle intact (err=%v)", err)
	}
}
