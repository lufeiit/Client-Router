// Package safelog provides structured logs that redact values known to carry
// credentials, configuration, subscription content, or identifying data.
package safelog

import (
	"io"
	"log"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	credentialPattern = regexp.MustCompile(`(?i)(auth-key|reality-key|uuid|password|token|secret)\s*[:=]\s*[^\s,;]+`)
	urlPattern        = regexp.MustCompile(`https?://[^\s"']+`)

	// IP/端口打码（与内核 `core/mihomo-lfexp/transport/lfexp/client.go` 的 MaskIPs **同款**）。
	//
	// 为什么应用层也要打：应用层日志（订阅探测、netsafe、镜像下载…）里会出现节点入口
	// 的 `host:port`，而内核那套只管写自己 stderr 的那部分。两处正则必须一致 —— 守卫
	// 脚本 `scripts/check-hardening.sh` 会断言这一点。
	//
	//   - IPv4 保留前两段、端口一并打码：151.243.38.18:18080 → 151.243.***.***
	//   - 方括号 IPv6（含端口）：[2400:c620:2e:761a::1]:28001 → [v6]***
	//   - 裸 IPv6（≥3 个冒号段，避开时间戳）：2400:c620:2e:761a::1 → v6:***
	//   - 显式端口字段：port=28001 → port=***
	ipMaskRe       = regexp.MustCompile(`(\d{1,3}\.\d{1,3})\.\d{1,3}\.\d{1,3}(?::\d{1,5})?`)
	ipv6MaskRe     = regexp.MustCompile(`\[[0-9a-fA-F:.]+\](?::\d{1,5})?`)
	ipv6BareMaskRe = regexp.MustCompile(`(?:[0-9a-fA-F]{1,4}:){3,}(?::?[0-9a-fA-F]{1,4})?`)
	portLabelRe    = regexp.MustCompile(`(?i)port\s*[=:]\s*\d{1,5}`)
)

// MaskIPs 对文本中的 IP/端口打掩码（导出：其它诊断出口也应直接用它）。
//
// ⚠️ **路由端例外（用户 2026-09-19 明确）**：**局域网/私网地址不打码** —— 路由是整网
// 出口，排障必须看得出是哪台内网设备。只打码公网地址（节点入口）。与内核
// `core/mihomo-lfexp/transport/lfexp/client.go` 的 `isVisibleAddr` 语义一致。
func MaskIPs(value string) string {
	value = ipv6MaskRe.ReplaceAllStringFunc(value, func(m string) string {
		if isVisibleAddr(m) {
			return m
		}
		return "[v6]***"
	})
	value = ipv6BareMaskRe.ReplaceAllStringFunc(value, func(m string) string {
		if isVisibleAddr(m) {
			return m
		}
		return "v6:***"
	})
	value = portLabelRe.ReplaceAllString(value, "port=***")
	return ipMaskRe.ReplaceAllStringFunc(value, func(m string) string {
		if isVisibleAddr(m) {
			return m
		}
		host := m
		if i := strings.IndexByte(host, ':'); i >= 0 {
			host = host[:i]
		}
		parts := strings.Split(host, ".")
		if len(parts) != 4 {
			return m
		}
		return parts[0] + "." + parts[1] + ".***.***"
	})
}

// isVisibleAddr 私网/回环/链路本地/未指定 ⇒ 不打码（局域网与设备自身）。
func isVisibleAddr(m string) bool {
	host := m
	if strings.HasPrefix(host, "[") {
		if i := strings.IndexByte(host, ']'); i >= 0 {
			host = host[1:i]
		}
	} else if strings.Count(host, ":") == 1 { // v4:port（裸 IPv6 会有 ≥2 个冒号）
		host = host[:strings.IndexByte(host, ':')]
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsUnspecified()
}

// ── 敏感主机登记（面板/订阅 API 域名）────────────────────────────────
//
// 用户 2026-09-19：**访问域名不要打码**（用户访问的站点要能在日志里看懂），
// **只打码 API 域名**（面板/订阅入口，属服务端基础设施）。
// 因此 URL 打码从「一律打码」改为「只打码已登记主机」。登记点见
// internal/v2board（每次建请求 URL）与 internal/manager（订阅入口列表）。
var (
	sensitiveHostMu sync.RWMutex
	sensitiveHosts  = map[string]struct{}{}
)

// RegisterSensitiveHost 登记一个需要打码的主机（大小写不敏感；忽略端口与方括号，
// 也接受 `https://host/path` 形式）。
func RegisterSensitiveHost(host string) {
	host = normalizeHost(host)
	if host == "" {
		return
	}
	sensitiveHostMu.Lock()
	sensitiveHosts[host] = struct{}{}
	sensitiveHostMu.Unlock()
}

// normalizeHost 把任意主机写法（host / host:port / [v6]:port / URL）归一化成小写主机名。
func normalizeHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
			return strings.ToLower(u.Hostname())
		}
		return ""
	}
	if u, err := url.Parse("//" + raw); err == nil && u.Hostname() != "" {
		return strings.ToLower(u.Hostname())
	}
	return strings.ToLower(strings.Trim(raw, "[]"))
}

// RegisterSensitiveURL 从 URL 里取主机登记（解析失败则忽略）。
func RegisterSensitiveURL(raw string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return
	}
	RegisterSensitiveHost(u.Hostname())
}

// isSensitiveHost 主机是否已登记（支持子域：登记 example.com 则 a.example.com 也算）。
func isSensitiveHost(host string) bool {
	host = strings.ToLower(host)
	if host == "" {
		return false
	}
	sensitiveHostMu.RLock()
	defer sensitiveHostMu.RUnlock()
	if _, ok := sensitiveHosts[host]; ok {
		return true
	}
	for h := range sensitiveHosts {
		if strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// Logger writes one-line key=value records suitable for router service logs.
type Logger struct {
	writer *log.Logger
}

// New returns a logger that writes to output without timestamps so the host
// service manager remains responsible for timestamping.
func New(output io.Writer) *Logger {
	return &Logger{writer: log.New(output, "", 0)}
}

// Info records an event and optional fields. Fields with sensitive names are
// retained as redacted markers so operators can diagnose the event without
// exposing secrets in persistent logs.
func (l *Logger) Info(event string, fields map[string]string) {
	l.writer.Print(format(event, fields))
}

func format(event string, fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := []string{"event=" + sanitize(event)}
	for _, key := range keys {
		value := fields[key]
		if isSensitiveKey(key) {
			value = "[redacted]"
		}
		parts = append(parts, sanitize(key)+"="+sanitize(value))
	}
	return strings.Join(parts, " ")
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, marker := range []string{
		"auth",
		"cipher",
		"config",
		"credential",
		"device",
		"email",
		"key",
		"password",
		"secret",
		"subscription",
		"token",
		"url",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func sanitize(value string) string {
	value = Redact(value)
	value = strings.ReplaceAll(value, "\n", "_")
	value = strings.ReplaceAll(value, "\r", "_")
	value = strings.ReplaceAll(value, " ", "_")
	return value
}

// Redact removes credential-looking key/value pairs and URLs from untrusted
// core log messages before they enter an in-memory telemetry buffer or browser.
// Redact 是**所有诊断出口的统一收口**：
//  1. 抹凭据（auth-key/uuid/token/…）
//  2. URL 只打码**已登记的面板/订阅 API 主机** —— 用户访问的域名保持可读（2026-09-19）
//  3. IP：只打码公网地址，局域网地址保持可读（路由排障需要）
func Redact(value string) string {
	value = credentialPattern.ReplaceAllString(value, "$1=[redacted]")
	value = urlPattern.ReplaceAllStringFunc(value, func(m string) string {
		if u, err := url.Parse(m); err == nil && isSensitiveHost(u.Hostname()) {
			return "[url]"
		}
		return m
	})
	return MaskIPs(value)
}
