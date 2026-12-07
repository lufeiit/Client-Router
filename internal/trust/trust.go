// Package trust builds the outbound HTTP transport used for panel and release
// traffic, optionally trusting the project's private CA bundle.
//
// LF.PEM 是双根 CA bundle（已含 dot-ca 的 CA），随部署放在受保护的证书目录
// （默认 /etc/router-lfexp/certs/LF.PEM）。面板与升级地址迁移 https 之后，
// 这些域名的证书由自有 CA 签发：把 LF.PEM 合并进系统根证书池，TLS 校验照常
// 进行 —— 不关掉验证，也不引入自签跳过。
package trust

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PEMNames 是证书目录里会被合并进信任根的文件名（大小写不敏感地匹配扩展名，
// 文件名匹配 LF.PEM）。
func isBundleName(name string) bool {
	if strings.EqualFold(name, "LF.PEM") {
		return true
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pem", ".crt", ".cer":
		return true
	}
	return false
}

// Pool 返回系统根证书 + 证书目录内 PEM bundle 的合并信任池。目录不存在或
// 文件缺失时只影响根集合内容，不报错（https 迁移前 LF.PEM 尚未部署）。
func Pool(certDir string) (*x509.CertPool, error) {
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if certDir == "" {
		return pool, nil
	}
	entries, err := os.ReadDir(certDir)
	if err != nil {
		if os.IsNotExist(err) {
			return pool, nil
		}
		return pool, fmt.Errorf("trust: read certificate directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !isBundleName(entry.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(certDir, entry.Name()))
		if err != nil {
			return pool, fmt.Errorf("trust: read %s: %w", entry.Name(), err)
		}
		// 单个 bundle 解析失败只影响它自己，不拖垮整个信任池。
		pool.AppendCertsFromPEM(data)
	}
	return pool, nil
}

// RefreshBundle 把发布包内的双根 CA bundle 同步进证书目录（文件名 LF.PEM）。
//
// 面板/升级地址切 https 之后，自有 CA 签的证书必须靠它才过校验。老安装里没有这份
// 文件，而“存在就跳过”的老逻辑又会让换根/加根永远落不到已部署的设备 —— 所以这里
// 按内容比对：源文件不存在什么都不做（老包本来没带）；内容不同才原子覆盖；内容相同
// 不写盘（不制造每次启动都动 0600 文件的无谓 IO）。源文件解析不出任何证书就报错，
// 绝不把坏 bundle 装进信任根。
func RefreshBundle(certDir, source string) (bool, error) {
	if certDir == "" || source == "" {
		return false, nil
	}
	data, err := os.ReadFile(source)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("trust: read CA bundle %s: %w", source, err)
	}
	if !x509.NewCertPool().AppendCertsFromPEM(data) {
		return false, fmt.Errorf("trust: %s contains no parseable certificate", source)
	}
	destination := filepath.Join(certDir, "LF.PEM")
	if current, err := os.ReadFile(destination); err == nil && bytes.Equal(current, data) {
		return false, nil
	}
	if err := os.MkdirAll(certDir, 0o700); err != nil {
		return false, fmt.Errorf("trust: create certificate directory: %w", err)
	}
	temporary := destination + ".new"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return false, fmt.Errorf("trust: write %s: %w", temporary, err)
	}
	if err := os.Rename(temporary, destination); err != nil {
		_ = os.Remove(temporary)
		return false, fmt.Errorf("trust: install %s: %w", destination, err)
	}
	return true, nil
}

// Transport 返回带合并信任根的 HTTP transport（保持系统默认代理与 HTTP/2）。
func Transport(certDir string) (*http.Transport, error) {
	base := http.DefaultTransport.(*http.Transport).Clone()
	pool, err := Pool(certDir)
	if err != nil {
		return nil, err
	}
	base.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	return base, nil
}

// Client 返回带合并信任根的 HTTP 客户端。timeout 必须 > 0（面板请求都有
// 超时预算，调用方按用途给）。
func Client(certDir string, timeout time.Duration) (*http.Client, error) {
	if timeout <= 0 {
		return nil, fmt.Errorf("trust: timeout must be positive")
	}
	transport, err := Transport(certDir)
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}
