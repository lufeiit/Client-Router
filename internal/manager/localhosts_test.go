package manager

import (
	"fmt"
	"strings"
	"testing"
)

func TestNormalizeLocalHostsAcceptsAndCanonicalizes(t *testing.T) {
	got, err := normalizeLocalHosts(map[string]string{
		"Router.LAN.": "192.168.1.1",  // 大小写 + 末尾点
		"*.lan":       " 10.0.0.1 ",   // 通配 + 两侧空格
		"v6.lan":      "2001:0db8::1", // IPv6 规范化
		"blocked.lan": "0.0.0.0",      // 映射到 0.0.0.0（可用于屏蔽）也要允许
	})
	if err != nil {
		t.Fatalf("normalize error = %v", err)
	}
	want := map[string]string{
		"router.lan":  "192.168.1.1",
		"*.lan":       "10.0.0.1",
		"v6.lan":      "2001:db8::1",
		"blocked.lan": "0.0.0.0",
	}
	for domain, addr := range want {
		if got[domain] != addr {
			t.Fatalf("normalize[%q] = %q, want %q (all=%v)", domain, got[domain], addr, got)
		}
	}
}

func TestNormalizeLocalHostsRejectsInvalid(t *testing.T) {
	cases := []struct {
		name  string
		hosts map[string]string
		want  string
	}{
		{"empty domain", map[string]string{"": "1.2.3.4"}, "invalid domain"},
		{"space in domain", map[string]string{"bad domain": "1.2.3.4"}, "invalid domain"},
		{"underscore", map[string]string{"bad_name.lan": "1.2.3.4"}, "invalid domain"},
		{"bad ip", map[string]string{"router.lan": "192.168.1.999"}, "invalid IP"},
		{"hostname instead of ip", map[string]string{"router.lan": "other.lan"}, "invalid IP"},
		{"wildcard only", map[string]string{"*": "1.2.3.4"}, "invalid domain"},
	}
	for _, tc := range cases {
		if _, err := normalizeLocalHosts(tc.hosts); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: error = %v, want contains %q", tc.name, err, tc.want)
		}
	}
}

func TestNormalizeLocalHostsBounds(t *testing.T) {
	tooMany := map[string]string{}
	for i := 0; i <= maxLocalHosts; i++ {
		tooMany[fmt.Sprintf("h%d.lan", i)] = "10.0.0.1"
	}
	if _, err := normalizeLocalHosts(tooMany); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("too many entries error = %v", err)
	}
	if got, err := normalizeLocalHosts(nil); err != nil || got != nil {
		t.Fatalf("empty input = (%v, %v), want (nil, nil)", got, err)
	}
}
