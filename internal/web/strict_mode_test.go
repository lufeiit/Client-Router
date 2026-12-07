package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// strictSession 在测试服务器上造一个已登录会话，返回带 Cookie/CSRF/Origin 的
// POST 请求构造器。
func strictSession(t *testing.T, server *Server) func(url, body string) *http.Request {
	t.Helper()
	server.sessions.put("strict-session", session{csrf: "strict-csrf", expires: time.Now().Add(time.Hour)})
	return func(url, body string) *http.Request {
		request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090"+url, strings.NewReader(body))
		request.Header.Set("Origin", "http://192.168.8.1:9090")
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-CSRF-Token", "strict-csrf")
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "strict-session"})
		return request
	}
}

func TestStrictModeRequiresSessionAndCSRF(t *testing.T) {
	backend := &fakeBackend{}
	server := newTestServer(backend)

	get := httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/strict-mode", nil)
	response := httptest.NewRecorder()
	server.handleStrictMode(response, get)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("GET without session = %d, want 401", response.Code)
	}

	post := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/strict-mode", strings.NewReader(`{"enabled":true}`))
	post.Header.Set("Content-Type", "application/json")
	postResponse := httptest.NewRecorder()
	server.handleStrictMode(postResponse, post)
	if postResponse.Code != http.StatusForbidden {
		t.Fatalf("POST without session/CSRF = %d, want 403", postResponse.Code)
	}
	if backend.strictMode {
		t.Fatal("strict mode must not change without a valid session")
	}
}

// TestStrictModeEnableRequiresAdminPassword：开启严格模式前必须已经设置管理
// 验证密码，否则开启后没有任何可用的第二因子。
func TestStrictModeEnableRequiresAdminPassword(t *testing.T) {
	backend := &fakeBackend{}
	server := newTestServer(backend)
	post := strictSession(t, server)
	response := httptest.NewRecorder()
	server.handleStrictMode(response, post("/api/strict-mode", `{"enabled":true}`))
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "admin_password_required") {
		t.Fatalf("enable without admin password = %d %s, want admin_password_required", response.Code, response.Body.String())
	}
	if backend.strictMode {
		t.Fatal("strict mode must stay off")
	}
}

func TestStrictModeEnableDoesNotNeedElevationDisableDoes(t *testing.T) {
	backend := &fakeBackend{adminHasPass: true, adminPass: "verify-pass"}
	server := newTestServer(backend)
	post := strictSession(t, server)

	// 开启：会话 + CSRF 即可（用户主动加固不该被拦）。
	response := httptest.NewRecorder()
	server.handleStrictMode(response, post("/api/strict-mode", `{"enabled":true}`))
	if response.Code != http.StatusOK {
		t.Fatalf("enable code=%d body=%s", response.Code, response.Body.String())
	}
	var result struct {
		Enabled     bool `json:"enabled"`
		HasPassword bool `json:"has_password"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil || !result.Enabled {
		t.Fatalf("enable result=%s err=%v", response.Body.String(), err)
	}

	// 关闭（严格模式已开、未带二次验证）：必须 403 elevation_required。
	response = httptest.NewRecorder()
	server.handleStrictMode(response, post("/api/strict-mode", `{"enabled":false}`))
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "elevation_required") {
		t.Fatalf("disable without elevation code=%d body=%s", response.Code, response.Body.String())
	}
	if !backend.strictMode {
		t.Fatal("a rejected disable must not change the persisted preference")
	}

	// 带正确的管理验证密码：关闭成功。
	response = httptest.NewRecorder()
	request := post("/api/strict-mode", `{"enabled":false}`)
	request.Header.Set("X-Verify-Password", "verify-pass")
	server.handleStrictMode(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("disable with verify password code=%d body=%s", response.Code, response.Body.String())
	}
	if backend.strictMode {
		t.Fatal("disable with a valid second factor must persist")
	}
}

// TestStrictModeUsesAdminPasswordNotDevPassword 锁住密码源：二次验证只认
// 管理验证密码，验证模式的密码（另一因子）不能替代。
func TestStrictModeUsesAdminPasswordNotDevPassword(t *testing.T) {
	backend := &fakeBackend{adminHasPass: true, adminPass: "verify-pass"}
	server := newTestServer(backend)
	post := strictSession(t, server)
	response := httptest.NewRecorder()
	server.handleStrictMode(response, post("/api/strict-mode", `{"enabled":true}`))
	if response.Code != http.StatusOK {
		t.Fatalf("enable code=%d", response.Code)
	}

	response = httptest.NewRecorder()
	request := post("/api/strict-mode", `{"enabled":false}`)
	request.Header.Set("X-Verify-Password", "dev-pass")
	server.handleStrictMode(response, request)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "invalid_verify_password") {
		t.Fatalf("disable with dev password = %d %s, want invalid_verify_password", response.Code, response.Body.String())
	}
	if !backend.strictMode {
		t.Fatal("a rejected disable must not change the persisted preference")
	}
}

func TestSensitiveEndpointsRequireElevationWhenStrict(t *testing.T) {
	backend := &fakeBackend{adminHasPass: true, adminPass: "verify-pass"}
	server := newTestServer(backend)
	post := strictSession(t, server)
	response := httptest.NewRecorder()
	server.handleStrictMode(response, post("/api/strict-mode", `{"enabled":true}`))
	if response.Code != http.StatusOK {
		t.Fatalf("enable code=%d", response.Code)
	}

	// 严格模式下，退出登录（敏感端点）无二次验证 → 403，会话仍在。
	response = httptest.NewRecorder()
	server.requireSession(server.requireElevated(server.handleLogout))(response, post("/api/logout", `{}`))
	if response.Code != http.StatusForbidden {
		t.Fatalf("logout without elevation = %d, want 403", response.Code)
	}
	if !server.sessions.exists("strict-session") {
		t.Fatal("a rejected logout must not clear sessions")
	}

	// 带管理验证密码 → 通过并登出；该会话进入 elevation 缓存。
	response = httptest.NewRecorder()
	request := post("/api/logout", `{}`)
	request.Header.Set("X-Verify-Password", "verify-pass")
	server.requireSession(server.requireElevated(server.handleLogout))(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("logout with verify password = %d body=%s", response.Code, response.Body.String())
	}
	if server.sessions.exists("strict-session") {
		t.Fatal("logout must clear the session")
	}
}

func TestElevationCacheSkipsRepeatPrompts(t *testing.T) {
	backend := &fakeBackend{adminHasPass: true, adminPass: "verify-pass"}
	server := newTestServer(backend)
	post := strictSession(t, server)
	response := httptest.NewRecorder()
	server.handleStrictMode(response, post("/api/strict-mode", `{"enabled":true}`))
	if response.Code != http.StatusOK {
		t.Fatalf("enable code=%d", response.Code)
	}

	request := post("/api/logout", `{}`)
	request.Header.Set("X-Verify-Password", "verify-pass")
	response = httptest.NewRecorder()
	server.requireSession(server.requireElevated(server.handleLogout))(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("first logout = %d", response.Code)
	}

	// 会话被登出清掉了；再造一个会话并直接验证 elevation 缓存语义：
	// markElevated 后 10 分钟内的敏感调用免密。
	server.sessions.put("elevated-session", session{csrf: "c", expires: time.Now().Add(time.Hour)})
	server.markElevated("elevated-session")
	elevated := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/logout", strings.NewReader(`{}`))
	elevated.Header.Set("Origin", "http://192.168.8.1:9090")
	elevated.Header.Set("X-CSRF-Token", "c")
	elevated.AddCookie(&http.Cookie{Name: sessionCookie, Value: "elevated-session"})
	response = httptest.NewRecorder()
	server.requireSession(server.requireElevated(server.handleLogout))(response, elevated)
	if response.Code != http.StatusOK {
		t.Fatalf("elevated logout = %d, want 200 without a second prompt", response.Code)
	}
	if backend.adminVerifyCnt != 1 {
		t.Fatalf("VerifyAdminPassword calls = %d, want 1 (elevation cache must absorb repeats)", backend.adminVerifyCnt)
	}
}
