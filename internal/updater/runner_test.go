package updater

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStartRejectsInvalidScriptURL(t *testing.T) {
	runner := NewRunner(t.TempDir(), t.TempDir())
	cases := map[string]error{
		"":                       ErrUpdateURLMissing,
		"   ":                    ErrUpdateURLMissing,
		"file:///tmp/install.sh": ErrUpdateURLInvalid,
		"ftp://example.com/a.sh": ErrUpdateURLInvalid,
		"example.com/install.sh": ErrUpdateURLInvalid,
		"https://":               ErrUpdateURLInvalid,
	}
	for value, want := range cases {
		if err := runner.Start(context.Background(), value); err != want {
			t.Fatalf("Start(%q) = %v, want %v", value, err, want)
		}
	}
}

// plainScriptServer 提供一个明文安装脚本服务器（以前的形式：安装脚本就是
// 给客户安装节点用的普通脚本）。
func plainScriptServer(script string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(script))
	}))
}

// TestStartRejectsHTTPWhenHTTPSRequired：REQUIRE_HTTPS 开启后 http 脚本拒绝。
func TestStartRejectsHTTPWhenHTTPSRequired(t *testing.T) {
	server := plainScriptServer("#!/bin/sh\nexit 0\n")
	defer server.Close()
	SetRequireHTTPS(true)
	t.Cleanup(func() { SetRequireHTTPS(false) })
	runner := NewRunner(t.TempDir(), t.TempDir())
	if err := runner.Start(context.Background(), server.URL+"/install.sh"); !errors.Is(err, ErrHTTPSRequired) {
		t.Fatalf("Start(http) = %v, want ErrHTTPSRequired", err)
	}
}

func TestStartRejectsBusyUpdate(t *testing.T) {
	dataDir := t.TempDir()
	runner := NewRunner(t.TempDir(), dataDir)
	if err := os.WriteFile(filepath.Join(dataDir, updateStateFile), []byte(
		`{"status":"running","expires_at":"`+stamp(time.Now().Add(10*time.Minute))+`"}`+"\n"), 0o600); err != nil {
		t.Fatalf("seed state: %v", err)
	}
	if err := runner.Start(context.Background(), "http://example.com/install.sh"); err != ErrUpdateBusy {
		t.Fatalf("Start with a running update = %v, want %v", err, ErrUpdateBusy)
	}
}

func TestStartAllowsRetryAfterSuccessfulUpdate(t *testing.T) {
	dataDir := t.TempDir()
	runner := NewRunner(t.TempDir(), dataDir)
	// 上一次更新成功：状态文件仍写着 running（完成状态在结果文件里），不能因此
	// 判定「更新进行中」而拦住用户的第二次更新。
	writeJSONFile(t, filepath.Join(dataDir, updateStateFile),
		`{"status":"running","script":"http://panel/a.sh","started_at":"`+stamp(time.Now())+`","expires_at":"`+stamp(time.Now().Add(updateTimeout))+`"}`)
	time.Sleep(10 * time.Millisecond)
	writeJSONFile(t, filepath.Join(dataDir, updateResultFile),
		`{"status":"done","exit_code":0,"finished_at":"`+stamp(time.Now())+`"}`)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "gone", http.StatusNotFound)
	}))
	defer server.Close()
	if err := runner.Start(context.Background(), server.URL+"/install.sh"); err == ErrUpdateBusy {
		t.Fatal("a finished update must not block the next one")
	}
}

func TestStartAllowsRetryAfterInterruptedUpdate(t *testing.T) {
	dataDir := t.TempDir()
	runner := NewRunner(t.TempDir(), dataDir)
	// 上一次更新被中断（服务被重启后没写回结果）且已过期：必须允许重新发起，
	// 否则设备会被一次失败的更新永久锁死。
	doc := `{"status":"running","expires_at":"` + stamp(time.Now().Add(-time.Minute)) + `"}` + "\n"
	if err := os.WriteFile(filepath.Join(dataDir, updateStateFile), []byte(doc), 0o600); err != nil {
		t.Fatalf("seed state: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "gone", http.StatusNotFound)
	}))
	defer server.Close()
	err := runner.Start(context.Background(), server.URL+"/install.sh")
	if err == nil || err == ErrUpdateBusy {
		t.Fatalf("Start after interrupted update = %v, want a download error", err)
	}
}

func TestStartReportsDownloadFailure(t *testing.T) {
	dataDir := t.TempDir()
	runner := NewRunner(t.TempDir(), dataDir)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "nope", http.StatusNotFound)
	}))
	defer server.Close()
	if err := runner.Start(context.Background(), server.URL+"/install.sh"); err == nil {
		t.Fatal("Start with HTTP 404 = nil, want error")
	}
	progress := runner.Progress()
	if progress.Status != UpdateFailed {
		t.Fatalf("status after failed download = %q, want %q", progress.Status, UpdateFailed)
	}
	if len(progress.Lines) == 0 {
		t.Fatal("failed download left no progress lines for the user to report")
	}
}

func TestStartReportsNonScriptContent(t *testing.T) {
	runner := NewRunner(t.TempDir(), t.TempDir())
	server := plainScriptServer("PK\x03\x04binary\x00payload")
	defer server.Close()
	if err := runner.Start(context.Background(), server.URL+"/install.bin"); err == nil {
		t.Fatal("Start with a binary payload = nil, want error")
	}
	if progress := runner.Progress(); progress.Status != UpdateFailed {
		t.Fatalf("status after rejecting content = %q, want %q", progress.Status, UpdateFailed)
	}
}

func TestStartExecutesScriptAndReportsProgress(t *testing.T) {
	dataDir := t.TempDir()
	runner := NewRunner(t.TempDir(), dataDir)
	script := "#!/bin/sh\necho 第一步：安装依赖\necho \\\"完成\\\"\nexit 0\n"
	server := plainScriptServer(script)
	defer server.Close()
	if err := runner.Start(context.Background(), server.URL+"/install.sh"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	var progress Progress
	for time.Now().Before(deadline) {
		progress = runner.Progress()
		if progress.Status != UpdateRunning {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if progress.Status != UpdateDone {
		t.Fatalf("status = %q (exit %v), want %q; log=%v", progress.Status, progress.ExitCode, UpdateDone, progress.Lines)
	}
	if progress.ExitCode == nil || *progress.ExitCode != 0 {
		t.Fatalf("exit code = %v, want 0", progress.ExitCode)
	}
	joined := strings.Join(progress.Lines, "\n")
	if !strings.Contains(joined, "第一步：安装依赖") || !strings.Contains(joined, "安装脚本退出码 0") {
		t.Fatalf("progress lines missing script output: %v", progress.Lines)
	}
	if progress.Script != server.URL+"/install.sh" || progress.StartedAt == "" || progress.FinishedAt == "" {
		t.Fatalf("progress metadata incomplete: %+v", progress)
	}
	if leftover, err := filepath.Glob(filepath.Join(dataDir, updateScriptPrefix+"*")); err == nil && len(leftover) > 0 {
		t.Fatalf("wrapper did not clean temporary files: %v", leftover)
	}
}

func TestStartReportsScriptFailure(t *testing.T) {
	runner := NewRunner(t.TempDir(), t.TempDir())
	server := plainScriptServer("#!/bin/sh\necho 下载失败\nexit 3\n")
	defer server.Close()
	if err := runner.Start(context.Background(), server.URL+"/install.sh"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	var progress Progress
	for time.Now().Before(deadline) {
		progress = runner.Progress()
		if progress.Status != UpdateRunning {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if progress.Status != UpdateFailed {
		t.Fatalf("status = %q, want %q; log=%v", progress.Status, UpdateFailed, progress.Lines)
	}
	if progress.ExitCode == nil || *progress.ExitCode != 3 {
		t.Fatalf("exit code = %v, want 3", progress.ExitCode)
	}
}

func TestProgressReportsStoredResult(t *testing.T) {
	dataDir := t.TempDir()
	runner := NewRunner(t.TempDir(), dataDir)
	started := time.Now().Add(-2 * time.Minute)
	writeJSONFile(t, filepath.Join(dataDir, updateStateFile),
		`{"status":"running","script":"http://panel/a.sh","previous":"/opt/router-lfexp/releases/old","started_at":"`+stamp(started)+`","expires_at":"`+stamp(started.Add(updateTimeout))+`"}`)
	// 结果文件比状态文件新：说明这是本次更新的结果。
	writeJSONFile(t, filepath.Join(dataDir, updateResultFile),
		`{"status":"done","exit_code":0,"finished_at":"`+stamp(started.Add(time.Minute))+`"}`)
	progress := runner.Progress()
	if progress.Status != UpdateDone || progress.Running {
		t.Fatalf("progress = %+v, want done", progress)
	}
	if progress.Script != "http://panel/a.sh" || progress.ExitCode == nil || *progress.ExitCode != 0 {
		t.Fatalf("progress metadata = %+v", progress)
	}
}

func TestProgressMarksInterruptedUpdateFailed(t *testing.T) {
	dataDir := t.TempDir()
	runner := NewRunner(t.TempDir(), dataDir)
	started := time.Now().Add(-2 * time.Hour)
	writeJSONFile(t, filepath.Join(dataDir, updateStateFile),
		`{"status":"running","started_at":"`+stamp(started)+`","expires_at":"`+stamp(started.Add(updateTimeout))+`"}`)
	progress := runner.Progress()
	if progress.Status != UpdateFailed {
		t.Fatalf("status = %q, want %q (stale running update must not hang the UI)", progress.Status, UpdateFailed)
	}
}

func TestProgressWithoutAnyUpdateIsIdle(t *testing.T) {
	runner := NewRunner(t.TempDir(), t.TempDir())
	if progress := runner.Progress(); progress.Status != UpdateIdle || progress.Running {
		t.Fatalf("progress = %+v, want idle", progress)
	}
}

func TestTailLogCleansControlSequencesAndCapsLines(t *testing.T) {
	dataDir := t.TempDir()
	runner := NewRunner(t.TempDir(), dataDir)
	var builder strings.Builder
	builder.WriteString("\x1b[32m下载中\x1b[0m\r 10%\n")
	for index := 0; index < updateTailLines+50; index++ {
		builder.WriteString("line-" + strconv.Itoa(index) + "\n")
	}
	writeJSONFile(t, filepath.Join(dataDir, updateLogFile), builder.String())
	lines := runner.tailLog()
	if len(lines) != updateTailLines {
		t.Fatalf("tail lines = %d, want %d", len(lines), updateTailLines)
	}
	if lines[len(lines)-1] != "line-"+strconv.Itoa(updateTailLines+49) {
		t.Fatalf("tail kept the wrong lines: %v", lines[len(lines)-1])
	}
	if strings.Contains(lines[0], "\x1b") {
		t.Fatalf("ANSI escape survived cleaning: %q", lines[0])
	}
}

func TestWrapperScriptRollsBackOnlyMissingRelease(t *testing.T) {
	runner := NewRunner("/opt/router-lfexp", t.TempDir())
	content := runner.wrapperScript("/tmp/install.sh", "/opt/router-lfexp/releases/1.2.3")
	for _, want := range []string{
		"/opt/router-lfexp/current",
		"/opt/router-lfexp/releases/1.2.3",
		`ln -sfn "$PREVIOUS" "$CURRENT"`,
		`if [ "$CODE" -eq 0 ]; then STATUS=done; else STATUS=failed; fi`,
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("wrapper script missing %q:\n%s", want, content)
		}
	}
}

func TestWrapperScriptKeepsInputsInsideStateDir(t *testing.T) {
	dataDir := t.TempDir()
	runner := NewRunner("/opt/router-lfexp", dataDir)
	// router-lfexp 以 PrivateTmp 运行时，服务自己的 /tmp 与 systemd 启动的包装器
	// 看到的不是同一个目录，临时文件必须留在数据目录里（实测过 /tmp 方案在 249
	// 上直接导致 "cannot open ... wrapper.sh"）。
	content := runner.wrapperScript(filepath.Join(dataDir, "update-script-abcd.sh"), "/opt/router-lfexp/releases/1.2.3")
	if want := "LOG='" + filepath.Join(dataDir, updateLogFile) + "'"; !strings.Contains(content, want) {
		t.Fatalf("wrapper does not use the state directory for its inputs (want %s):\n%s", want, content)
	}
	if strings.Contains(content, "/tmp/router-lfexp-update-") {
		t.Fatalf("wrapper still stages its inputs under the service-private /tmp:\n%s", content)
	}
}

// TestWrapperRollbackDecision 真实执行包装脚本，验证回滚只在「current 指向一个并
// 不存在的目录」时发生。之前 prefix 被包在双引号里，反而把引号当成了字面字符，
// 目录明明存在也被判为不存在 —— 静态断言看不出这类问题，只能跑一遍。
func TestWrapperRollbackDecision(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "releases", "old")
	other := filepath.Join(root, "releases", "other")
	for _, dir := range []string{old, other} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("prepare %s: %v", dir, err)
		}
	}
	current := filepath.Join(root, "current")
	dataDir := t.TempDir()
	runner := NewRunner(root, dataDir)

	run := func(target string) string {
		t.Helper()
		_ = os.Remove(current)
		if err := os.Symlink(target, current); err != nil {
			t.Fatalf("link current: %v", err)
		}
		script := filepath.Join(dataDir, updateScriptPrefix+"fail.sh")
		if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 3\n"), 0o700); err != nil {
			t.Fatalf("write script: %v", err)
		}
		wrapper := filepath.Join(dataDir, updateScriptPrefix+"fail.wrapper.sh")
		if err := os.WriteFile(wrapper, []byte(runner.wrapperScript(script, old)), 0o700); err != nil {
			t.Fatalf("write wrapper: %v", err)
		}
		if err := exec.Command("/bin/sh", wrapper).Run(); err == nil {
			t.Fatal("wrapper running a failing script must exit non-zero")
		}
		content, err := os.ReadFile(filepath.Join(dataDir, updateLogFile))
		if err != nil {
			t.Fatalf("read log: %v", err)
		}
		return string(content)
	}

	output := run(other)
	if strings.Contains(output, "已回滚") {
		t.Fatalf("rolled back although the new release directory exists:\n%s", output)
	}
	if target, err := os.Readlink(current); err != nil || target != other {
		t.Fatalf("current = %q (%v), want %q", target, err, other)
	}

	output = run(filepath.Join(root, "releases", "missing"))
	if !strings.Contains(output, "已回滚") {
		t.Fatalf("a missing release directory did not trigger a rollback:\n%s", output)
	}
	if target, err := os.Readlink(current); err != nil || target != old {
		t.Fatalf("after rollback current = %q (%v), want %q", target, err, old)
	}
}

func TestShellQuoteEscapesSingleQuotes(t *testing.T) {
	if got := shellQuote("/tmp/it's here.log"); got != `'/tmp/it'\''s here.log'` {
		t.Fatalf("shellQuote = %s", got)
	}
}

func writeJSONFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
