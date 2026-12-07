package web

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"router-lfexp/internal/manager"
	"router-lfexp/internal/selftest"
)

// fakeSelfTestScript 造一个可预测的冒烟脚本：第一行带上参数（便于断言命中了脚本），
// 第二行报告密码是否经环境变量到达（命令不该带密码），然后按 wantExit 退出。
func fakeSelfTestScript(t *testing.T, wantExit int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "fake-smoke.sh")
	body := "#!/bin/sh\n" +
		"echo \"FAKE level=$2 host=$4\"\n" +
		"echo \"FAKE password-from-env=$([ -n \"$SMOKE_PASSWORD\" ] && echo ok || echo missing)\"\n" +
		// 密码绝不允许出现在 argv（ps 可见）：脚本自己检查一遍实参。
		"echo \"FAKE argv-has-password=$(case \"$*\" in *secret-pass*) echo yes;; *) echo no;; esac)\"\n" +
		"exit " + string(rune('0'+wantExit)) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatalf("写假脚本失败: %v", err)
	}
	return path
}

// selfTestRequest 造一个带合法会话的请求，走 requireSession/requireAuthenticated 包装，
// 顺带覆盖路由注册与会话校验。
func selfTestRequest(t *testing.T, server *Server, method, path, body string, withCSRF bool) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, "http://192.168.8.1:9090"+path, reader)
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	if withCSRF {
		request.Header.Set("X-CSRF-Token", "csrf")
	}
	response := httptest.NewRecorder()
	if withCSRF {
		server.requireSession(server.handleSelfTestStart)(response, request)
	} else {
		server.requireAuthenticated(server.handleSelfTestProgress)(response, request)
	}
	return response
}

func newSelfTestServer(t *testing.T, scriptPath string) (*Server, *selftest.Runner, string) {
	t.Helper()
	server := newTestServer(&fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}})
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	if scriptPath == "" {
		return server, nil, ""
	}
	dataDir := t.TempDir()
	runner := selftest.NewRunner(dataDir, scriptPath)
	server.selftest = runner
	return server, runner, dataDir
}

// 没有执行器（未接线的构建）时，两个接口都必须明确报 selftest_unavailable，
// 而不是 500 或空响应，前端据此决定是否显示自测按钮。
func TestSelfTestUnavailableWithoutRunner(t *testing.T) {
	server, _, _ := newSelfTestServer(t, "")
	start := selfTestRequest(t, server, http.MethodPost, "/api/selftest/start", `{"level":"P1","host":"1.2.3.4"}`, true)
	if start.Code != http.StatusServiceUnavailable || !strings.Contains(start.Body.String(), "selftest_unavailable") {
		t.Fatalf("start code=%d body=%s", start.Code, start.Body.String())
	}
	progress := selfTestRequest(t, server, http.MethodGet, "/api/selftest", "", false)
	if progress.Code != http.StatusServiceUnavailable || !strings.Contains(progress.Body.String(), "selftest_unavailable") {
		t.Fatalf("progress code=%d body=%s", progress.Code, progress.Body.String())
	}
}

// 参数非法必须在启动前就被拒（错误码可被前端区分），不能起一个必然失败的子进程。
func TestSelfTestStartRejectsInvalidOptions(t *testing.T) {
	server, runner, _ := newSelfTestServer(t, fakeSelfTestScript(t, 0))
	cases := []struct {
		name string
		body string
		want string
	}{
		{"level 非法", `{"level":"P9"}`, "selftest_level_invalid"},
		{"P1 缺 host", `{"level":"P1"}`, "selftest_host_required"},
		{"P2 缺凭据", `{"level":"P2","host":"1.2.3.4"}`, "selftest_credentials_required"},
	}
	for _, c := range cases {
		response := selfTestRequest(t, server, http.MethodPost, "/api/selftest/start", c.body, true)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), c.want) {
			t.Fatalf("%s: code=%d body=%s", c.name, response.Code, response.Body.String())
		}
	}
	if runner.Running() {
		t.Fatal("参数非法时不应真的跑起来")
	}
}

// 端到端：POST 启动 -> 假脚本执行 -> GET 读到 done 与退出码，且密码只走环境变量。
func TestSelfTestStartAndProgressEndToEnd(t *testing.T) {
	server, runner, dataDir := newSelfTestServer(t, fakeSelfTestScript(t, 0))
	body := `{"level":"P1","host":"192.168.8.1","password":"secret-pass"}`
	start := selfTestRequest(t, server, http.MethodPost, "/api/selftest/start", body, true)
	if start.Code != http.StatusOK {
		t.Fatalf("start code=%d body=%s", start.Code, start.Body.String())
	}
	var started struct {
		Progress selftest.State  `json:"progress"`
		Result   selftest.Result `json:"result"`
	}
	if err := json.NewDecoder(start.Body).Decode(&started); err != nil {
		t.Fatalf("start 响应无法解析: %v", err)
	}
	if started.Progress.Status != selftest.StatusRunning && started.Progress.Status != selftest.StatusDone {
		t.Fatalf("启动后状态异常: %+v", started.Progress)
	}
	if strings.Contains(started.Progress.Command, "secret-pass") {
		t.Fatalf("命令行泄漏了密码: %s", started.Progress.Command)
	}
	if !strings.Contains(started.Progress.Command, "fake-smoke.sh") {
		t.Fatalf("命令未指向脚本: %s", started.Progress.Command)
	}

	deadline := time.Now().Add(5 * time.Second)
	var got struct {
		Progress selftest.State  `json:"progress"`
		Result   selftest.Result `json:"result"`
	}
	for {
		progress := selfTestRequest(t, server, http.MethodGet, "/api/selftest", "", false)
		if progress.Code != http.StatusOK {
			t.Fatalf("progress code=%d body=%s", progress.Code, progress.Body.String())
		}
		if err := json.NewDecoder(progress.Body).Decode(&got); err != nil {
			t.Fatalf("progress 响应无法解析: %v", err)
		}
		if got.Result.Status == selftest.StatusDone || got.Result.Status == selftest.StatusFailed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("自测迟迟未出结果: %+v", got.Progress)
		}
		time.Sleep(20 * time.Millisecond)
	}

	if got.Result.Status != selftest.StatusDone || got.Result.ExitCode != 0 {
		t.Fatalf("结果异常: %+v", got.Result)
	}
	logText := strings.Join(got.Progress.Lines, "\n")
	if !strings.Contains(logText, "FAKE level=P1 host=192.168.8.1") {
		t.Fatalf("日志未包含脚本输出: %s", logText)
	}
	if !strings.Contains(logText, "password-from-env=ok") {
		t.Fatalf("密码没有经环境变量送达脚本: %s", logText)
	}
	if !strings.Contains(logText, "argv-has-password=no") {
		t.Fatalf("密码出现在子进程命令行里（ps 可见）: %s", logText)
	}
	if runner.Running() {
		t.Fatal("结束后不应仍在运行")
	}
	// 结果文件必须落盘：脚本重启服务后，前端只靠它判断成败。
	if _, err := os.Stat(filepath.Join(dataDir, selftest.ResultFile)); err != nil {
		t.Fatalf("结果文件缺失: %v", err)
	}
}

// 只测 web.Start 的接线：Options.SelfTest 必须真的进到 Server 上，否则 main.go 里
// 传了执行器也白搭（接口一直报 selftest_unavailable）。
func TestStartWiresSelfTestRunner(t *testing.T) {
	runner := selftest.NewRunner(t.TempDir(), fakeSelfTestScript(t, 0))
	// Start 要求显式端口（0 会被拒），先借一个空闲端口再放掉。
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("取空闲端口: %v", err)
	}
	port := uint16(probe.Addr().(*net.TCPAddr).Port)
	_ = probe.Close()
	server, err := Start(Options{ListenAddress: "127.0.0.1", Port: port, Backend: &fakeBackend{}, SelfTest: runner})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = server.Close(context.Background()) }()
	if server.selftest != runner {
		t.Fatal("SelfTest 未接线到 Server")
	}
}

// 脚本失败（如节点不可用）时，接口仍要如实报告退出码，不能吞成“完成”。
func TestSelfTestReportsFailureExitCode(t *testing.T) {
	server, _, _ := newSelfTestServer(t, fakeSelfTestScript(t, 3))
	start := selfTestRequest(t, server, http.MethodPost, "/api/selftest/start", `{"level":"P0"}`, true)
	if start.Code != http.StatusOK {
		t.Fatalf("start code=%d body=%s", start.Code, start.Body.String())
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		progress := selfTestRequest(t, server, http.MethodGet, "/api/selftest", "", false)
		var got struct {
			Result selftest.Result `json:"result"`
		}
		if err := json.NewDecoder(progress.Body).Decode(&got); err != nil {
			t.Fatalf("progress 响应无法解析: %v", err)
		}
		// idle/running 都表示还没出结果（idle = 结果文件尚未写入）。
		if got.Result.Status == selftest.StatusDone || got.Result.Status == selftest.StatusFailed {
			if got.Result.Status != selftest.StatusFailed || got.Result.ExitCode != 3 {
				t.Fatalf("失败结果异常: %+v", got.Result)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("自测迟迟未出结果")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
