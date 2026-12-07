package safelog

import (
	"bytes"
	"strings"
	"testing"
)

func TestInfoRedactsSensitiveValues(t *testing.T) {
	var output bytes.Buffer
	logger := New(&output)
	logger.Info("subscription_refreshed", map[string]string{
		"device_id":        "router-id",
		"subscription_url": "https://private.example.test/sub",
		"result":           "success",
	})
	line := output.String()
	for _, secret := range []string{"router-id", "private.example.test"} {
		if strings.Contains(line, secret) {
			t.Fatalf("log contains sensitive value %q: %s", secret, line)
		}
	}
	if !strings.Contains(line, "result=success") || !strings.Contains(line, "device_id=[redacted]") {
		t.Fatalf("log = %q, want redacted structured output", line)
	}
}

// 凭据一律抹掉；URL 只打码**已登记的面板/订阅 API 主机**（2026-09-19 起，
// 用户访问的域名保持可读）。
func TestRedactRemovesCredentialsAndMasksRegisteredURLs(t *testing.T) {
	RegisterSensitiveHost("panel.example.test")
	value := Redact("auth-key: abc123 connect https://panel.example.test/sub token=xyz")
	for _, secret := range []string{"abc123", "panel.example.test", "xyz"} {
		if strings.Contains(value, secret) {
			t.Fatalf("Redact() leaked %q in %q", secret, value)
		}
	}
}

// 未登记（用户访问的）域名不打码 —— 否则路由日志没法排障。
func TestRedactKeepsVisitedDomainsReadable(t *testing.T) {
	value := Redact("visit https://www.baidu.com/s?wd=hello from https://cdn.other.test/a.js")
	if !strings.Contains(value, "www.baidu.com") || !strings.Contains(value, "cdn.other.test") {
		t.Fatalf("访问域名不应被打码：%q", value)
	}
}

// 子域也按登记主机打码（登记 example.test ⇒ cdn.example.test 也打码）。
func TestRedactMasksRegisteredSubdomains(t *testing.T) {
	RegisterSensitiveHost("shop.example.test")
	value := Redact("mirror https://cdn.shop.example.test/sub")
	if strings.Contains(value, "shop.example.test") {
		t.Fatalf("已登记主机的子域也应打码：%q", value)
	}
}
