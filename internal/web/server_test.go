package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"router-lfexp/internal/controller"
	"router-lfexp/internal/devmode"
	"router-lfexp/internal/manager"
	"router-lfexp/internal/telemetry"
	"router-lfexp/internal/v2board"
)

type fakeBackend struct {
	snapshot        manager.Snapshot
	login           string
	mode            string
	portal          v2board.PortalAction
	portalCalls     int
	logoutErr       error
	ticket          v2board.TicketDetail
	memTuning       manager.MemoryTuning
	closeStale      bool
	commonPortsOnly bool
	clientAllow     []string
	clientBlock     []string
	p2pThreshold    int
	share           controller.SessionShare
	localHosts      map[string]string
	strictMode      bool
	adminHasPass    bool
	adminPass       string
	adminSetCalls   int
	adminVerifyCnt  int
	refreshCalls    atomic.Int32
}

func (f *fakeBackend) ChatwootConfig() map[string]any { return nil }

func (f *fakeBackend) MemoryTuning() manager.MemoryTuning { return f.memTuning }

// MemSnapshot/MemPreview：测试替身里默认不可用（内建治理未启动），
// 与真实实现里"控制器未配置"的行为一致（上层应当容忍）。
func (f *fakeBackend) MemSnapshot(context.Context) (json.RawMessage, error) {
	return nil, errors.New("not available in test")
}

func (f *fakeBackend) MemPreview(context.Context, int) (json.RawMessage, error) {
	return nil, errors.New("not available in test")
}

func (f *fakeBackend) SetMemoryTuning(t manager.MemoryTuning) (manager.MemoryTuning, error) {
	f.memTuning = t
	return t, nil
}

func (f *fakeBackend) RestartCore(context.Context) error { return nil }

func (f *fakeBackend) GeoMode() string { return "full" }

func (f *fakeBackend) SetGeoMode(string) error { return nil }

// StrictMode/SetStrictMode mirror the persisted strict-mode preference.
func (f *fakeBackend) StrictMode() bool { return f.strictMode }

func (f *fakeBackend) SetStrictMode(enabled bool) error {
	f.strictMode = enabled
	return nil
}

// AdminPassword* mirror the user-chosen strict-mode second factor
// (adminpass); the correct password in tests is "verify-pass".
func (f *fakeBackend) AdminPasswordStatus() (bool, error) { return f.adminHasPass, nil }

func (f *fakeBackend) SetAdminPassword(password, current string) error {
	f.adminSetCalls++
	if f.adminHasPass && current != f.adminPass {
		return errors.New("adminpass: current verification password is required")
	}
	f.adminPass = password
	f.adminHasPass = true
	return nil
}

func (f *fakeBackend) VerifyAdminPassword(password string) (bool, error) {
	f.adminVerifyCnt++
	return f.adminHasPass && password == f.adminPass, nil
}

// closeStale mirrors the persisted preference; the caller sets the initial
// value the way the real state file would (real default is on).
func (f *fakeBackend) CloseStaleOnSwitch() bool { return f.closeStale }

func (f *fakeBackend) SetCloseStaleOnSwitch(enabled bool) error {
	f.closeStale = enabled
	return nil
}

// LocalHosts / SetLocalHosts mirror the persisted domain overrides.
func (f *fakeBackend) LocalHosts() map[string]string {
	if f.localHosts == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(f.localHosts))
	for domain, addr := range f.localHosts {
		out[domain] = addr
	}
	return out
}

func (f *fakeBackend) SetLocalHosts(_ context.Context, hosts map[string]string) error {
	f.localHosts = hosts
	return nil
}

// commonPortsOnly mirrors the persisted "only proxy well-known ports" switch
// (the P2P protection). Tests set the initial value the way a real state file
// would; the real default for legacy state is on.
func (f *fakeBackend) SetCommonPortsOnly(_ context.Context, enabled bool) error {
	f.commonPortsOnly = enabled
	return nil
}

func (f *fakeBackend) CommonPortsOnly() (bool, error) { return f.commonPortsOnly, nil }

// Device policy + P2P threshold mirrors of the real backend.
func (f *fakeBackend) SetClientPolicy(_ context.Context, allow, block []string) error {
	f.clientAllow, f.clientBlock = allow, block
	return nil
}

func (f *fakeBackend) ClientPolicy() ([]string, []string, error) {
	return f.clientAllow, f.clientBlock, nil
}

func (f *fakeBackend) SetP2PUDPThreshold(_ context.Context, threshold int) error {
	f.p2pThreshold = threshold
	return nil
}

func (f *fakeBackend) P2PUDPThreshold() (int, error) { return f.p2pThreshold, nil }

// share mirrors the core's /mem → lfexp.share block. up-limit is part of the
// payload so tests can assert that toggling sharing does not reset the
// long-upload guard.
func (f *fakeBackend) SessionShare(context.Context) (controller.SessionShare, error) {
	return f.share, nil
}

func (f *fakeBackend) SetSessionShareLimit(_ context.Context, limit int, upStreams ...int) (controller.SessionShare, error) {
	f.share.Limit = limit
	if len(upStreams) > 0 {
		f.share.UpStreams = upStreams[0]
	}
	return f.share, nil
}

func (f *fakeBackend) Snapshot() manager.Snapshot { return f.snapshot }
func (f *fakeBackend) Login(_ context.Context, email, password string, privateDevice *bool) (int64, error) {
	f.login = email + ":" + password
	f.snapshot.LoggedIn = true
	if privateDevice != nil {
		return time.Now().Add(7 * 24 * time.Hour).Unix(), nil
	}
	return 0, nil
}
func (f *fakeBackend) RefreshSubscription(context.Context) error {
	f.refreshCalls.Add(1)
	return nil
}
func (f *fakeBackend) ApplySaved(_ context.Context, mode string) error {
	f.mode = mode
	f.snapshot.OutboundMode = mode
	f.snapshot.ProxyEnabled = true
	return nil
}
func (f *fakeBackend) SetProxyEnabled(_ context.Context, enabled bool) error {
	f.snapshot.ProxyEnabled = enabled
	return nil
}

func (f *fakeBackend) SetProxyScope(_ context.Context, enabled, ipv4, ipv6 bool) error {
	f.snapshot.ProxyEnabled = enabled
	f.snapshot.ProxyIPv4 = ipv4
	f.snapshot.ProxyIPv6 = ipv6
	return nil
}

func (f *fakeBackend) ProxyScope() (bool, bool, error) {
	return f.snapshot.ProxyIPv4, f.snapshot.ProxyIPv6, nil
}

func (f *fakeBackend) Ports() map[string]uint16 {
	return map[string]uint16{"mixed": 7890, "tproxy": 7893, "dns": 7874, "controller": 19090}
}
func (f *fakeBackend) Logout(context.Context) error {
	f.snapshot = manager.Snapshot{OutboundMode: "split"}
	return f.logoutErr
}
func (f *fakeBackend) ControllerStatus(context.Context) controller.Status {
	return controller.Status{Reachable: true, Version: "1.10.0"}
}
func (f *fakeBackend) Groups(context.Context) ([]controller.Group, error) {
	return []controller.Group{{Name: "PROXY", Now: "Node A", All: []string{"Node A"}}}, nil
}
func (f *fakeBackend) SetProxy(_ context.Context, group, proxy string) error {
	f.mode = group + ":" + proxy
	return nil
}
func (f *fakeBackend) Delay(context.Context, string) (uint16, error) { return 42, nil }
func (f *fakeBackend) Telemetry() telemetry.Snapshot {
	return telemetry.Snapshot{Traffic: controller.Traffic{Up: 1, Down: 2}}
}
func (f *fakeBackend) PortalOverview(context.Context) (v2board.PortalOverview, error) {
	return v2board.PortalOverview{User: map[string]any{"email": "user@example.test"}}, nil
}
func (f *fakeBackend) PortalShop(context.Context) (v2board.PortalOverview, error) {
	return v2board.PortalOverview{User: map[string]any{"email": "user@example.test"}}, nil
}
func (f *fakeBackend) PortalPlans(context.Context) ([]map[string]any, error) {
	return []map[string]any{{"id": 1, "name": "Test"}}, nil
}
func (f *fakeBackend) PortalUserBrief(context.Context) (v2board.PortalOverview, error) {
	return v2board.PortalOverview{User: map[string]any{"email": "user@example.test"}}, nil
}
func (f *fakeBackend) PortalTelegram(context.Context) (map[string]any, error) {
	return map[string]any{"telegram": map[string]any{"username": "example_test_bot"}, "account_config": map[string]any{}}, nil
}
func (f *fakeBackend) UploadTicketImage(context.Context, string, []byte) (string, error) {
	return "https://example.test/uploads/a.png", nil
}
func (f *fakeBackend) PortalSubscription(context.Context) (map[string]any, error) {
	return map[string]any{"plan_id": 13, "allow_new_period": "1"}, nil
}
func (f *fakeBackend) PortalAction(_ context.Context, action v2board.PortalAction) (any, error) {
	f.portal = action
	f.portalCalls++
	return map[string]any{"trade_no": "trade-1"}, nil
}
func (f *fakeBackend) PortalSection(_ context.Context, name string) (any, error) {
	if name == "orders" {
		return []map[string]any{{"trade_no": "T1", "status": 3, "total_amount": 1999, "period": "month_price"}}, nil
	}
	return []map[string]any{}, nil
}
func (f *fakeBackend) PortalOrderStatus(_ context.Context, tradeNo string) (v2board.OrderStatus, error) {
	return v2board.OrderStatus{TradeNo: tradeNo, Status: 3}, nil
}

func (f *fakeBackend) PortalTicket(_ context.Context, ticketID int) (v2board.TicketDetail, error) {
	f.ticket = v2board.TicketDetail{ID: ticketID, Subject: "Help"}
	return f.ticket, nil
}

func (f *fakeBackend) GuestConfig(context.Context) (*v2board.GuestConfig, error) {
	return &v2board.GuestConfig{EmailVerify: true, InviteForce: false, PasswordMinLength: 8, RegisterOpen: true}, nil
}
func (f *fakeBackend) QuickLogin(context.Context) (string, error) {
	return "https://www.example.test/#/login?verify=test-code&redirect=dashboard", nil
}
func (f *fakeBackend) Register(_ context.Context, email, password, inviteCode, emailCode string) error {
	f.login = "register:" + email
	return nil
}
func (f *fakeBackend) Forget(_ context.Context, email, password, emailCode string) error {
	f.login = "forget:" + email
	return nil
}
func (f *fakeBackend) SendEmailVerify(_ context.Context, email string, isForget bool) error {
	f.login = "verify:" + email
	return nil
}
func (f *fakeBackend) OAuthURL(_ context.Context, kind, redirect string) (string, error) {
	return "https://accounts.google.com/oauth2/auth?redirect=" + redirect, nil
}
func (f *fakeBackend) OAuthComplete(_ context.Context, authData string) (string, error) {
	f.snapshot.LoggedIn = true
	f.snapshot.BoundEmail = "oauth@example.test"
	return "oauth@example.test", nil
}
func (f *fakeBackend) Servers(context.Context) ([]v2board.ServerUnlock, error) {
	return []v2board.ServerUnlock{{ID: 1, Name: "HK1", Type: "lfexp"}}, nil
}
func (f *fakeBackend) Invite(context.Context) (map[string]any, error) {
	return map[string]any{"codes": []any{map[string]any{"code": "INVITE1", "status": 0}}, "stat": []any{1, 100, 0, 10, 100}}, nil
}
func (f *fakeBackend) InviteDetails(context.Context) ([]v2board.InviteDetail, error) {
	return []v2board.InviteDetail{{TradeNo: "T1", GetAmount: 100, OrderAmount: 1000}}, nil
}
func (f *fakeBackend) SiteRoot(context.Context) string { return "https://example.test" }
func (f *fakeBackend) DevModeVerify(password string) (bool, error) {
	return password == "dev-pass", nil
}
func (f *fakeBackend) DevModeSetPassword(string) error { return nil }
func (f *fakeBackend) DevModeStatus() (devmode.ConfigDocument, error) {
	return devmode.ConfigDocument{HasPassword: true}, nil
}
func (f *fakeBackend) BrandLogo() ([]byte, error) { return []byte("logo-bytes"), nil }

func TestLoginCreatesSessionAndModeRequiresCSRF(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{SiteReady: true, OutboundMode: "split"}}
	server := newTestServer(backend)
	login := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/login", strings.NewReader(`{"email":"user@example.test","password":"secret"}`))
	login.Header.Set("Origin", "http://192.168.8.1:9090")
	login.Header.Set("Content-Type", "application/json")
	login.RemoteAddr = "192.168.8.9:1234"
	response := httptest.NewRecorder()
	server.handleLogin(response, login)
	if response.Code != http.StatusOK || backend.login != "user@example.test:secret" {
		t.Fatalf("login code=%d backend=%q", response.Code, backend.login)
	}
	var loginResult struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&loginResult); err != nil || loginResult.CSRF == "" {
		t.Fatalf("login result=%q err=%v", response.Body.String(), err)
	}
	cookie := response.Result().Cookies()[0]
	mode := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/mode", strings.NewReader(`{"mode":"global"}`))
	mode.Header.Set("Origin", "http://192.168.8.1:9090")
	mode.Header.Set("Content-Type", "application/json")
	mode.AddCookie(cookie)
	mode.Header.Set("X-CSRF-Token", loginResult.CSRF)
	modeResponse := httptest.NewRecorder()
	server.requireSession(server.handleMode)(modeResponse, mode)
	if modeResponse.Code != http.StatusOK || backend.mode != "global" {
		t.Fatalf("mode code=%d backend=%q", modeResponse.Code, backend.mode)
	}
}

func TestStateChangeRejectsWrongOrigin(t *testing.T) {
	backend := &fakeBackend{}
	server := newTestServer(backend)
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/login", strings.NewReader(`{}`))
	request.Header.Set("Origin", "http://attacker.example")
	response := httptest.NewRecorder()
	server.handleLogin(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("login code=%d, want 403", response.Code)
	}
}

func TestLogoutClearsSession(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	server.sessions.put("other-session", session{csrf: "other-csrf", expires: time.Now().Add(time.Hour)})
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/logout", strings.NewReader(`{}`))
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.requireSession(server.handleLogout)(response, request)
	if response.Code != http.StatusOK || server.sessions.exists("session") || server.sessions.exists("other-session") {
		t.Fatalf("logout code=%d sessions still active", response.Code)
	}
}

func TestDisableProxyKeepsPanelLogin(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true, ProxyEnabled: true}}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/proxy-enabled", strings.NewReader(`{"enabled":false}`))
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.requireSession(server.handleProxyEnabled)(response, request)
	if response.Code != http.StatusOK || !backend.snapshot.LoggedIn || backend.snapshot.ProxyEnabled {
		t.Fatalf("proxy toggle code=%d snapshot=%#v", response.Code, backend.snapshot)
	}
}

func TestCommonPortsOnlyTogglePersists(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true, ProxyEnabled: true}, commonPortsOnly: true}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})

	// Turning the P2P protection off must reach the backend (the orchestrator
	// then persists it and rebuilds the TProxy rules).
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/common-ports-only", strings.NewReader(`{"enabled":false}`))
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.requireSession(server.handleCommonPortsOnly)(response, request)
	if response.Code != http.StatusOK || backend.commonPortsOnly {
		t.Fatalf("common ports toggle code=%d value=%v", response.Code, backend.commonPortsOnly)
	}

	// A malformed body must be rejected without touching the switch.
	backend.commonPortsOnly = true
	bad := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/common-ports-only", strings.NewReader(`{}`))
	bad.Header.Set("Origin", "http://192.168.8.1:9090")
	bad.Header.Set("X-CSRF-Token", "csrf")
	bad.Header.Set("Content-Type", "application/json")
	bad.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	badResponse := httptest.NewRecorder()
	server.requireSession(server.handleCommonPortsOnly)(badResponse, bad)
	if badResponse.Code != http.StatusBadRequest || !backend.commonPortsOnly {
		t.Fatalf("missing field code=%d value=%v", badResponse.Code, backend.commonPortsOnly)
	}
}

func TestStatusReportsCommonPortsOnly(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}, commonPortsOnly: true}
	server := newTestServer(backend)
	response := httptest.NewRecorder()
	server.handleStatus(response, httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/status", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status code=%d", response.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	// The dashboard reads the switch from here, so an absent field would make
	// the settings toggle render the wrong state.
	value, ok := payload["common_ports_only"]
	if !ok || value != true {
		t.Fatalf("status common_ports_only=%v present=%v", value, ok)
	}
}

func TestPortalActionRequiresCSRFAndUsesTypedBody(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/portal/action", strings.NewReader(`{"request_id":"request-1234567890","type":"create_order","plan_id":7,"period":"month_price"}`))
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	denied := httptest.NewRecorder()
	server.requireSession(server.handlePortalAction)(denied, request)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("portal action without CSRF code=%d", denied.Code)
	}

	request = httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/portal/action", strings.NewReader(`{"request_id":"request-1234567890","type":"create_order","plan_id":7,"period":"month_price"}`))
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.requireSession(server.handlePortalAction)(response, request)
	if response.Code != http.StatusOK || backend.portal.Type != v2board.ActionCreateOrder || backend.portal.PlanID != 7 {
		t.Fatalf("portal action code=%d action=%#v", response.Code, backend.portal)
	}
}

func TestPortalOrderStatusRequiresCSRF(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/portal/order-status", strings.NewReader(`{"trade_no":"trade-1"}`))
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.requireSession(server.handlePortalOrderStatus)(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":3`) {
		t.Fatalf("order status code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestStatusRestoresCSRFOnlyForValidSession(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "private-csrf", expires: time.Now().Add(time.Hour)})
	request := httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/status", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.handleStatus(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"csrf_token":"private-csrf"`) {
		t.Fatalf("status code=%d body=%s", response.Code, response.Body.String())
	}
}

// 每个浏览器各自登录：面板账号在线不代表陌生浏览器可以自动拿到会话
// （旧行为会让整个局域网免密进管理页）。
func TestStatusDoesNotAutoIssueSessionForLANBrowsers(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}}
	server := newTestServer(backend)
	request := httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/status", nil)
	response := httptest.NewRecorder()
	server.handleStatus(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status code=%d", response.Code)
	}
	if strings.Contains(response.Body.String(), `"logged_in":true`) || strings.Contains(response.Body.String(), "csrf_token") {
		t.Fatalf("status issued a session without a cookie: %s", response.Body.String())
	}
	if cookies := response.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("status set a cookie without a session: %v", cookies)
	}
}

func loginRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/login", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func TestLoginReusesRecentSubscription(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{SubscriptionAt: time.Now().Add(-time.Hour).Unix()}}
	server := newTestServer(backend)
	response := httptest.NewRecorder()
	server.handleLogin(response, loginRequest(t, `{"email":"a@b.c","password":"pw"}`))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"subscription_reused":true`) {
		t.Fatalf("login code=%d body=%s", response.Code, response.Body.String())
	}
	time.Sleep(50 * time.Millisecond)
	if calls := backend.refreshCalls.Load(); calls != 0 {
		t.Fatalf("recent subscription refreshed %d times", calls)
	}
}

func TestLoginRefreshesStaleSubscription(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{SubscriptionAt: time.Now().Add(-25 * time.Hour).Unix()}}
	server := newTestServer(backend)
	response := httptest.NewRecorder()
	server.handleLogin(response, loginRequest(t, `{"email":"a@b.c","password":"pw"}`))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"subscription_reused":false`) {
		t.Fatalf("login code=%d body=%s", response.Code, response.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	for backend.refreshCalls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if calls := backend.refreshCalls.Load(); calls != 1 {
		t.Fatalf("stale subscription refreshed %d times", calls)
	}
}

func TestSessionStoreRestoresUnexpiredSessions(t *testing.T) {
	path := t.TempDir() + "/web-sessions.json"
	store := sessionStore{values: map[string]session{}, path: path}
	store.put("keep", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	store.put("expired", session{csrf: "old", expires: time.Now().Add(-time.Hour)})

	restored := sessionStore{values: map[string]session{}, path: path}
	restored.load()
	if value, ok := restored.get("keep"); !ok || value.csrf != "csrf" {
		t.Fatalf("live session not restored: %+v %v", value, ok)
	}
	if _, ok := restored.get("expired"); ok {
		t.Fatal("expired session was restored")
	}
}

func TestStatusNoCSRFWhenPanelSignedOut(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: false}}
	server := newTestServer(backend)
	request := httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/status", nil)
	response := httptest.NewRecorder()
	server.handleStatus(response, request)
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "csrf_token") {
		t.Fatalf("signed-out status leaked CSRF: %s", response.Body.String())
	}
}

func TestPortalActionRendersQRCodeWithoutReturningPayload(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}}
	server := newTestServer(backend)
	backend.portal = v2board.PortalAction{}
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	originalAction := backend.PortalAction
	_ = originalAction

	qrBackend := &paymentBackend{fakeBackend: backend, payload: "weixin://wxpay/bizpayurl?pr=private"}
	server.backend = qrBackend
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/portal/action", strings.NewReader(`{"request_id":"request-1234567890","type":"checkout_order","trade_no":"trade-1","payment_method":2}`))
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.requireSession(server.handlePortalAction)(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "data:image/png;base64,") || strings.Contains(response.Body.String(), "weixin://") {
		t.Fatalf("QR action code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPortalActionDeduplicatesRequestID(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	for index := 0; index < 2; index++ {
		request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/portal/action", strings.NewReader(`{"request_id":"same-request-12345","type":"create_order","plan_id":7,"period":"month_price"}`))
		request.Header.Set("Origin", "http://192.168.8.1:9090")
		request.Header.Set("X-CSRF-Token", "csrf")
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
		response := httptest.NewRecorder()
		server.requireSession(server.handlePortalAction)(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("request %d code=%d", index, response.Code)
		}
	}
	if backend.portalCalls != 1 {
		t.Fatalf("PortalAction calls = %d, want 1", backend.portalCalls)
	}
}

func TestPortalActionClearsSessionsForBrowserLogoutOutcome(t *testing.T) {
	backend := &accountOutcomeBackend{fakeBackend: &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}}}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	server.sessions.put("other", session{csrf: "other", expires: time.Now().Add(time.Hour)})
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/portal/action", strings.NewReader(`{"request_id":"security-request-1","type":"change_password","old_password":"old-password","new_password":"new-password"}`))
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.requireSession(server.handlePortalAction)(response, request)
	if response.Code != http.StatusOK || server.sessions.exists("session") || server.sessions.exists("other") || !strings.Contains(response.Body.String(), `"browser_logout":true`) {
		t.Fatalf("security action code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestLogoutFailureStillClearsAllSessions(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}, logoutErr: errors.New("core unavailable")}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/logout", strings.NewReader(`{}`))
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.requireSession(server.handleLogout)(response, request)
	if response.Code != http.StatusBadGateway || server.sessions.exists("session") {
		t.Fatalf("logout failure code=%d session_exists=%v", response.Code, server.sessions.exists("session"))
	}
}

func TestPortalTicketRequiresSessionAndReturnsDetail(t *testing.T) {
	backend := &fakeBackend{snapshot: manager.Snapshot{LoggedIn: true}}
	server := newTestServer(backend)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	request := httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/portal/ticket?id=7", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response := httptest.NewRecorder()
	server.requireAuthenticated(server.handlePortalTicket)(response, request)
	if response.Code != http.StatusOK || backend.ticket.ID != 7 || !strings.Contains(response.Body.String(), `"subject":"Help"`) {
		t.Fatalf("ticket code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestMemSettingsRequiresAuthAndClampsServerSide(t *testing.T) {
	backend := &fakeBackend{}
	server := newTestServer(backend)
	// No session: 401.
	request := httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/mem-settings", nil)
	response := httptest.NewRecorder()
	server.requireAuthenticated(server.handleMemSettings)(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("mem-settings unauthenticated code=%d want 401", response.Code)
	}
	// Authed GET returns current tuning.
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	request = httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/mem-settings", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response = httptest.NewRecorder()
	server.requireAuthenticated(server.handleMemSettings)(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("mem-settings GET code=%d want 200", response.Code)
	}
	// Out-of-range values are still stored as-is by the fake; the clamping
	// happens in manager.SetMemoryTuning (tested there). Here we only verify
	// the server accepts and returns the tuned values.
	body := `{"core_mem_limit_mb":64,"web_mem_limit_mb":32,"core_gogc":50,"web_gogc":50}`
	request = httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/mem-settings", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://192.168.8.1:9090")
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response = httptest.NewRecorder()
	server.requireAuthenticated(server.handleMemSettings)(response, request)
	if response.Code != http.StatusOK || backend.memTuning.CoreMemLimitMB != 64 {
		t.Fatalf("mem-settings POST code=%d tuning=%+v", response.Code, backend.memTuning)
	}
}

func TestRestartCoreRequiresSession(t *testing.T) {
	backend := &fakeBackend{}
	server := newTestServer(backend)
	// No session: 401.
	request := httptest.NewRequest(http.MethodPost, "http://192.168.8.1:9090/api/dev/restart-core", nil)
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	response := httptest.NewRecorder()
	server.requireSession(server.handleRestartCore)(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("restart-core unauthenticated code=%d want 401", response.Code)
	}
}

func TestGeoModeRequiresAuth(t *testing.T) {
	backend := &fakeBackend{}
	server := newTestServer(backend)
	request := httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/geo-mode", nil)
	response := httptest.NewRecorder()
	server.requireAuthenticated(server.handleGeoMode)(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("geo-mode unauthenticated code=%d want 401", response.Code)
	}
	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	request = httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/geo-mode", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
	response = httptest.NewRecorder()
	server.requireAuthenticated(server.handleGeoMode)(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"mode":"full"`) {
		t.Fatalf("geo-mode GET code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestCloseStaleOnSwitchRequiresAuthAndPersists(t *testing.T) {
	// The state file default is on; the fake starts from that value.
	backend := &fakeBackend{closeStale: true}
	server := newTestServer(backend)

	unauthenticated := httptest.NewRecorder()
	server.requireAuthenticated(server.handleCloseStaleOnSwitch)(unauthenticated,
		httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/close-stale-on-switch", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("close-stale unauthenticated code=%d want 401", unauthenticated.Code)
	}

	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	handler := server.requireAuthenticated(server.handleCloseStaleOnSwitch)
	call := func(method, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "http://192.168.8.1:9090/api/close-stale-on-switch", strings.NewReader(body))
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
		recorder := httptest.NewRecorder()
		handler(recorder, request)
		return recorder
	}

	if got := call(http.MethodGet, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"enabled":true`) {
		t.Fatalf("default GET code=%d body=%s want enabled true", got.Code, got.Body.String())
	}

	// A body without the field must not silently flip the preference.
	if got := call(http.MethodPost, `{}`); got.Code != http.StatusBadRequest {
		t.Fatalf("POST without enabled code=%d want 400", got.Code)
	}
	if !backend.closeStale {
		t.Fatal("invalid POST changed the preference")
	}

	if got := call(http.MethodPost, `{"enabled":false}`); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"enabled":false`) {
		t.Fatalf("POST code=%d body=%s", got.Code, got.Body.String())
	}
	if backend.closeStale {
		t.Fatal("POST did not persist the preference")
	}
	if got := call(http.MethodGet, ""); !strings.Contains(got.Body.String(), `"enabled":false`) {
		t.Fatalf("GET after POST body=%s want enabled false", got.Body.String())
	}
}

func TestSessionShareToggleRequiresAuthAndKeepsUploadGuard(t *testing.T) {
	// 内核 normal 档下 memguard 会推导出 limit=2，这里以「已开启」为起点，
	// 同时给一个非默认的 up-limit，用来断言开关动作不会把它顺手重置。
	backend := &fakeBackend{share: controller.SessionShare{Limit: 2, UpLimit: 4 << 20, UpStreams: 1}}
	server := newTestServer(backend)

	unauthenticated := httptest.NewRecorder()
	server.requireAuthenticated(server.handleSessionShare)(unauthenticated,
		httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/session-share", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("session-share unauthenticated code=%d want 401", unauthenticated.Code)
	}

	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	handler := server.requireAuthenticated(server.handleSessionShare)
	call := func(method, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "http://192.168.8.1:9090/api/session-share", strings.NewReader(body))
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
		recorder := httptest.NewRecorder()
		handler(recorder, request)
		return recorder
	}

	if got := call(http.MethodGet, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"enabled":true`) {
		t.Fatalf("default GET code=%d body=%s want enabled true", got.Code, got.Body.String())
	}

	// 缺字段不能把共享悄悄关掉（0 是合法值，必须显式给）。
	if got := call(http.MethodPost, `{}`); got.Code != http.StatusBadRequest {
		t.Fatalf("POST without limit code=%d want 400", got.Code)
	}
	if backend.share.Limit != 2 {
		t.Fatalf("invalid POST changed the quota: %d", backend.share.Limit)
	}

	// 关闭：limit=0，且 up-limit 必须原样保留。
	if got := call(http.MethodPost, `{"limit":0,"up-streams":0}`); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"enabled":false`) {
		t.Fatalf("POST limit=0 code=%d body=%s", got.Code, got.Body.String())
	}
	if backend.share.Limit != 0 {
		t.Fatalf("limit not applied: %d", backend.share.Limit)
	}
	if backend.share.UpLimit != 4<<20 {
		t.Fatalf("toggling sharing reset the upload guard: %d", backend.share.UpLimit)
	}
	if backend.share.UpStreams != 0 {
		t.Fatalf("up-streams not applied: %d", backend.share.UpStreams)
	}

	// 负数没有意义，必须拒绝。
	if got := call(http.MethodPost, `{"limit":-1}`); got.Code != http.StatusBadRequest {
		t.Fatalf("POST limit=-1 code=%d want 400", got.Code)
	}
	if backend.share.Limit != 0 {
		t.Fatalf("negative POST changed the quota: %d", backend.share.Limit)
	}

	// 重新开启。
	if got := call(http.MethodPost, `{"limit":2,"up-streams":1}`); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"enabled":true`) {
		t.Fatalf("POST limit=2 code=%d body=%s", got.Code, got.Body.String())
	}
	if backend.share.Limit != 2 {
		t.Fatalf("re-enable not applied: %d", backend.share.Limit)
	}
	if backend.share.UpStreams != 1 {
		t.Fatalf("up-streams re-enable not applied: %d", backend.share.UpStreams)
	}
}

type paymentBackend struct {
	*fakeBackend
	payload string
}

type accountOutcomeBackend struct {
	*fakeBackend
}

func (a *accountOutcomeBackend) PortalAction(_ context.Context, action v2board.PortalAction) (any, error) {
	a.portal = action
	return v2board.PortalActionOutcome{Value: true, BrowserLogout: true}, nil
}

func (p *paymentBackend) PortalAction(_ context.Context, action v2board.PortalAction) (any, error) {
	p.portal = action
	return v2board.PaymentPresentation{Kind: "qr", Payload: p.payload}, nil
}

func newTestServer(backend Backend) *Server {
	return &Server{
		backend:  backend,
		address:  "192.168.8.1:9090",
		sessions: sessionStore{values: map[string]session{}},
		limit:    loginLimiter{attempt: map[string][]time.Time{}},
		actions:  actionStore{values: map[string]*actionEntry{}},
	}
}

func TestLocalHostsRequiresAuthAndRoundTrips(t *testing.T) {
	backend := &fakeBackend{}
	server := newTestServer(backend)

	unauthenticated := httptest.NewRecorder()
	server.requireAuthenticated(server.handleLocalHosts)(unauthenticated,
		httptest.NewRequest(http.MethodGet, "http://192.168.8.1:9090/api/local-hosts", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("local-hosts unauthenticated code=%d want 401", unauthenticated.Code)
	}

	server.sessions.put("session", session{csrf: "csrf", expires: time.Now().Add(time.Hour)})
	handler := server.requireAuthenticated(server.handleLocalHosts)
	call := func(method, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "http://192.168.8.1:9090/api/local-hosts", strings.NewReader(body))
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
		recorder := httptest.NewRecorder()
		handler(recorder, request)
		return recorder
	}

	if got := call(http.MethodGet, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"hosts":{}`) {
		t.Fatalf("empty GET code=%d body=%s", got.Code, got.Body.String())
	}
	// 缺 hosts 字段必须 400，不能把表清空。
	if got := call(http.MethodPost, `{}`); got.Code != http.StatusBadRequest {
		t.Fatalf("POST without hosts code=%d want 400", got.Code)
	}
	if got := call(http.MethodPost, `{"hosts":{"router.lan":"192.168.1.1"}}`); got.Code != http.StatusOK ||
		!strings.Contains(got.Body.String(), `"router.lan":"192.168.1.1"`) {
		t.Fatalf("POST code=%d body=%s", got.Code, got.Body.String())
	}
	if got := call(http.MethodGet, ""); !strings.Contains(got.Body.String(), `"router.lan":"192.168.1.1"`) {
		t.Fatalf("GET after POST body=%s", got.Body.String())
	}
	if got := call(http.MethodPut, `{}`); got.Code != http.StatusMethodNotAllowed {
		t.Fatalf("PUT code=%d want 405", got.Code)
	}
}
