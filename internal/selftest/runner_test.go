package selftest

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeScript 造一个可预测的冒烟脚本：输出两行后按 wantExit 退出。
func fakeScript(t *testing.T, wantExit int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "fake-smoke.sh")
	body := "#!/bin/sh\necho \"[PASS] level=$2 host=$4\"\necho \"[PASS] password-from-env=$([ -n \"$SMOKE_PASSWORD\" ] && echo ok || echo missing)\"\nexit " + string(rune('0'+wantExit)) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatalf("写假脚本失败: %v", err)
	}
	return path
}

func waitIdle(t *testing.T, r *Runner, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !r.Running() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("自测超时未结束")
}

func TestOptionsNormalizeAndValidate(t *testing.T) {
	if got := (Options{}).Normalize(); got.Level != "P1" || got.Port != 9090 {
		t.Fatalf("默认应为 P1/9090，实际 %+v", got)
	}
	cases := []struct {
		name string
		opts Options
		want error
	}{
		{"非法 level", Options{Level: "P9"}, ErrLevelInvalid},
		{"P1 缺 host", Options{Level: "P1"}, ErrHostRequired},
		{"P2 缺凭据", Options{Level: "P2", Host: "1.2.3.4"}, ErrCredentialsRequired},
		{"P0 不需要 host", Options{Level: "P0"}, nil},
		{"P2 反例仍要凭据", Options{Level: "P2", Host: "h", ExpectCode: "account_suspended"}, ErrCredentialsRequired},
	}
	for _, c := range cases {
		if err := c.opts.Normalize().Validate(); !errors.Is(err, c.want) {
			t.Errorf("%s: err=%v，期望 %v", c.name, err, c.want)
		}
	}
}

// 核心契约：跑完必须留下 result 文件（重启后 CI/前端只靠它判断成败）+ state 文件 + 日志。
func TestRunWritesResultStateAndLog(t *testing.T) {
	dir := t.TempDir()
	r := NewRunner(dir, fakeScript(t, 0))

	if err := r.Start(context.Background(), Options{Level: "P1", Host: "192.168.100.9", Password: "secret"}, "api"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitIdle(t, r, 5*time.Second)

	res := r.Result()
	if res.Status != StatusDone || res.ExitCode != 0 {
		t.Fatalf("结果文件应为 done/0，实际 %+v", res)
	}
	if res.Level != "P1" {
		t.Fatalf("结果应带 level，实际 %+v", res)
	}

	prog := r.Progress()
	if prog.Status != StatusDone {
		t.Fatalf("进度状态应为 done，实际 %+v", prog)
	}
	joined := strings.Join(prog.Lines, "\n")
	if !strings.Contains(joined, "[PASS] level=P1") {
		t.Fatalf("进度里应包含脚本输出，实际：%s", joined)
	}
	// 密码必须通过环境变量传到脚本（不进命令行）
	if !strings.Contains(joined, "password-from-env=ok") {
		t.Fatalf("密码应通过 SMOKE_PASSWORD 传入，实际：%s", joined)
	}
	if strings.Contains(prog.Command, "secret") {
		t.Fatalf("命令行描述里不得出现密码：%s", prog.Command)
	}
	for _, name := range []string{StateFile, ResultFile, LogFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("应生成 %s：%v", name, err)
		}
	}
	// 日志逐行落盘（含时间戳前缀）
	logData, _ := os.ReadFile(filepath.Join(dir, LogFile))
	if !strings.Contains(string(logData), "[PASS] level=P1") {
		t.Fatalf("日志文件内容不对：%s", string(logData))
	}
}

func TestRunKeepsFailureExitCode(t *testing.T) {
	dir := t.TempDir()
	r := NewRunner(dir, fakeScript(t, 1))
	if err := r.Start(context.Background(), Options{Level: "P0"}, "api"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitIdle(t, r, 5*time.Second)
	res := r.Result()
	if res.Status != StatusFailed || res.ExitCode != 1 {
		t.Fatalf("应记录 failed/exit=1，实际 %+v", res)
	}
}

// 单实例：跑着的时候第二次启动必须被拒绝（否则两条自测互相覆盖日志与结果）。
func TestStartRejectsConcurrentRun(t *testing.T) {
	dir := t.TempDir()
	slow := filepath.Join(dir, "slow.sh")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\nsleep 1\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(dir, slow)
	if err := r.Start(context.Background(), Options{Level: "P0"}, "api"); err != nil {
		t.Fatalf("首次 Start: %v", err)
	}
	if err := r.Start(context.Background(), Options{Level: "P0"}, "api"); !errors.Is(err, ErrBusy) {
		t.Fatalf("并发应返回 ErrBusy，实际 %v", err)
	}
	waitIdle(t, r, 5*time.Second)
}

// 触发文件：读完即删（避免反复触发）；非法内容不触发且不残留。
func TestCheckTriggerConsumesFile(t *testing.T) {
	dir := t.TempDir()
	r := NewRunner(dir, fakeScript(t, 0))
	trigger := filepath.Join(dir, TriggerFile)

	payload, _ := json.Marshal(Options{Level: "P1", Host: "192.168.100.9"})
	if err := os.WriteFile(trigger, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	r.CheckTrigger(context.Background())
	if _, err := os.Stat(trigger); !os.IsNotExist(err) {
		t.Fatal("触发文件应被读完即删")
	}
	waitIdle(t, r, 5*time.Second)
	if res := r.Result(); res.Status != StatusDone {
		t.Fatalf("触发文件应跑完一次自测，实际 %+v", res)
	}
	if prog := r.Progress(); prog.Trigger != "file" {
		t.Fatalf("来源应记为 file，实际 %q", prog.Trigger)
	}

	// 非法 JSON：不触发、文件仍被删掉（否则会一直重试）
	if err := os.WriteFile(trigger, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := readModTime(t, filepath.Join(dir, ResultFile))
	r.CheckTrigger(context.Background())
	if _, err := os.Stat(trigger); !os.IsNotExist(err) {
		t.Fatal("非法触发文件也应被删除")
	}
	if after := readModTime(t, filepath.Join(dir, ResultFile)); !after.Equal(before) {
		t.Fatal("非法触发文件不应改动结果文件")
	}
}

func TestProgressIdleWhenNeverRun(t *testing.T) {
	r := NewRunner(t.TempDir(), "/nonexistent")
	if got := r.Progress(); got.Status != StatusIdle {
		t.Fatalf("未跑过时状态应为 idle，实际 %q", got.Status)
	}
	if got := r.Result(); got.Status != StatusIdle {
		t.Fatalf("未跑过时结果应为 idle，实际 %q", got.Status)
	}
}

// 启动失败（脚本不存在）也要留下失败痕迹，而不是静默无声。
func TestRunRecordsStartFailure(t *testing.T) {
	dir := t.TempDir()
	r := NewRunner(dir, filepath.Join(dir, "missing.sh"))
	// 校验通过后才会起进程；这里用 P0（不需要 host）。
	if err := r.Start(context.Background(), Options{Level: "P0"}, "api"); err != nil {
		t.Fatalf("Start 应接受参数（失败在子进程）: %v", err)
	}
	waitIdle(t, r, 5*time.Second)
	if res := r.Result(); res.Status != StatusFailed {
		t.Fatalf("脚本不存在应记为 failed，实际 %+v", res)
	}
}

func readModTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info.ModTime()
}
