package safelog

import (
	"strings"
	"testing"
)

// TestRedactMasksIPsAndPorts 应用层诊断出口的打码契约（跨端对比 #6，2026-09-19）。
//
// 应用层日志里会出现节点入口的 host:port（订阅探测挑最快主机、netsafe 报告、
// 镜像下载失败信息…），内核那套 MaskIPs 只管它自己 stderr 的那部分。这里把
// 「Redact 必须同时打码 IP/端口」钉死。
//
// 注意：用例与内核 `core/mihomo-lfexp/transport/lfexp/mask_test.go` 同源，
// 守卫脚本 `scripts/check-hardening.sh` 还会断言两边正则集合一致。
func TestRedactMasksIPsAndPorts(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"IPv4+端口", "picked fastest: 151.243.38.18:18080", "picked fastest: 151.243.***.***"},
		{"方括号 IPv6+端口", "dial -> [2400:c620:2e:761a::1]:28001", "dial -> [v6]***"},
		{"裸 IPv6（压缩写法）", "resolved 2400:c620:2e:761a::1 ok", "resolved v6:*** ok"},
		{"port= 字段", "dial ok node=zz.example.test port=28001", "dial ok node=zz.example.test port=***"},
		{"时间戳不被误伤", "2026-09-19 21:03:01.778 netsafe ok 203.0.113.9:80", "2026-09-19 21:03:01.778 netsafe ok 203.0.***.***"},
		{"路由例外：局域网 IPv4 不打码", "lan 192.168.100.10:52344 10.1.2.3:80", "lan 192.168.100.10:52344 10.1.2.3:80"},
		{"路由例外：回环 / IPv6 ULA 不打码", "127.0.0.1:7890 [::1]:80 fd00::1", "127.0.0.1:7890 [::1]:80 fd00::1"},
	}
	for _, c := range cases {
		if got := Redact(c.in); got != c.want {
			t.Errorf("%s：Redact(%q) = %q，期望 %q", c.name, c.in, got, c.want)
		}
	}
}

// TestRedactKeepsExistingCredentialRedaction 回归：原有「凭据 + URL」打码不能被 IP
// 打码改动破坏（两者是同一条流水线上的两段）。
func TestRedactKeepsExistingCredentialRedaction(t *testing.T) {
	RegisterSensitiveHost("private.example.test")
	value := Redact("auth-key: abc123 connect https://private.example.test/sub token=xyz from 47.103.204.9:443")
	for _, secret := range []string{"abc123", "private.example.test", "xyz", "204.9"} {
		if strings.Contains(value, secret) {
			t.Fatalf("Redact() 泄漏 %q：%s", secret, value)
		}
	}
	if !strings.Contains(value, "auth-key=[redacted]") {
		t.Fatalf("凭据打码格式应保持：%s", value)
	}
}
