package diag

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"strings"
	"testing"
	"time"
)

// TestStrictMaskRedactsAllAddresses 断言**所有** IP 都被打码。
//
// 这条是 #3 的核心：路由的 safelog 有意保留私网地址（排障要看是哪台内网设备），
// 但上报出去的东西不该带内网拓扑 —— 二次掩码必须把私网也打掉。
func TestStrictMaskRedactsAllAddresses(t *testing.T) {
	cases := []struct {
		in       string
		mustGone []string
	}{
		{"peer=192.168.100.254:6600", []string{"192.168.100.254", "6600"}},
		{"gateway 10.0.0.1 up", []string{"10.0.0.1"}},
		{"node 151.243.38.18:18080", []string{"151.243.38.18", "18080"}},
		{"loopback 127.0.0.1", []string{"127.0.0.1"}},
		{"v6 [2400:c620:2e:761a::1]:28001", []string{"2400:c620:2e:761a::1", "28001"}},
	}
	for _, tc := range cases {
		got := StrictMask(tc.in)
		for _, gone := range tc.mustGone {
			if strings.Contains(got, gone) {
				t.Fatalf("StrictMask(%q) = %q，仍然包含 %q", tc.in, got, gone)
			}
		}
	}
}

// TestStrictMaskRedactsCredentials 凭据字段必须打掉。
func TestStrictMaskRedactsCredentials(t *testing.T) {
	got := StrictMask("uuid=abc-123 auth-key=deadbeef password=hunter2")
	for _, gone := range []string{"abc-123", "deadbeef", "hunter2"} {
		if strings.Contains(got, gone) {
			t.Fatalf("凭据没打码：%q 仍含 %q", got, gone)
		}
	}
}

// TestStrictMaskKeepsPlainText 普通文本不该被误伤（尤其时间戳里的冒号）。
func TestStrictMaskKeepsPlainText(t *testing.T) {
	in := "2026-11-01T08:00:00+08:00 core_started"
	got := StrictMask(in)
	if !strings.Contains(got, "core_started") || !strings.Contains(got, "2026-11-01T08:00:00") {
		t.Fatalf("普通文本被误伤：%q -> %q", in, got)
	}
}

// TestBuildRoundTrip 校验上报体：data = base64(gzip(明文))，sha = sha256(明文)。
func TestBuildRoundTrip(t *testing.T) {
	lines := []string{
		"panel pulled 3 users",
		"peer=192.168.100.254:6600 connected",
	}
	payload, err := Build("router-lfexp 1.0.19 host=test", lines)
	if err != nil {
		t.Fatalf("Build 失败：%v", err)
	}
	if payload.Lines != len(lines) {
		t.Fatalf("Lines = %d，want %d", payload.Lines, len(lines))
	}

	raw, err := base64.StdEncoding.DecodeString(payload.Data)
	if err != nil {
		t.Fatalf("data 不是合法 base64：%v", err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("data 不是 gzip：%v", err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("解压失败：%v", err)
	}

	// sha 必须对**明文**（不是 gzip 之后）
	sum := sha256.Sum256(plain)
	if hex.EncodeToString(sum[:]) != payload.SHA {
		t.Fatalf("sha 与明文不匹配：got %s want %s", payload.SHA, hex.EncodeToString(sum[:]))
	}
	// 明文里不能出现私网地址（二次打码生效）
	if strings.Contains(string(plain), "192.168.100.254") {
		t.Fatalf("上报明文仍含私网地址：%s", plain)
	}
	if !strings.Contains(string(plain), "panel pulled 3 users") {
		t.Fatalf("普通行丢失：%s", plain)
	}
}

// TestPolicyBootstrapWindow 面板未答复时，只有引导窗口内才采集。
func TestPolicyBootstrapWindow(t *testing.T) {
	p := &Policy{firstSeen: time.Now()}
	if !p.Active() {
		t.Fatal("刚启动应在引导窗口内")
	}
	if p.Reason() != "bootstrap" {
		t.Fatalf("Reason = %q，want bootstrap", p.Reason())
	}
	// 面板明确答复「关」后立即停止
	p.Apply(false)
	if p.Active() {
		t.Fatal("面板答复关闭后仍在采集")
	}
	if p.Reason() != "none" {
		t.Fatalf("Reason = %q，want none", p.Reason())
	}
}

// TestPolicyUserLease 面板开启 → 7 天租约；到期自动停。
func TestPolicyUserLease(t *testing.T) {
	p := &Policy{firstSeen: time.Now()}
	p.Apply(true)
	if !p.Active() {
		t.Fatal("面板开启后应采集")
	}
	if p.Reason() != "user" {
		t.Fatalf("Reason = %q，want user", p.Reason())
	}
	// 租约到点后应自动停
	p.until = time.Now().Add(-time.Second)
	if p.Active() {
		t.Fatal("租约到期后仍在采集")
	}
}

// TestPolicyBootstrapExpires 引导窗口超时后不再采集。
func TestPolicyBootstrapExpires(t *testing.T) {
	p := &Policy{firstSeen: time.Now().Add(-BootstrapWindow - time.Minute)}
	if p.Active() {
		t.Fatal("引导窗口已过，不该继续采集")
	}
}

// TestCollectorRing 环形缓冲只保留最近 N 行。
func TestCollectorRing(t *testing.T) {
	c := NewCollector(3)
	for _, line := range []string{"a", "b", "c", "d", "e"} {
		c.Add(line)
	}
	got := c.Snapshot()
	if len(got) != 3 {
		t.Fatalf("快照 %d 行，want 3", len(got))
	}
	if got[0] != "c" || got[2] != "e" {
		t.Fatalf("保留的不是最近 3 行：%v", got)
	}
}
