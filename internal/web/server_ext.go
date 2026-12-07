package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"router-lfexp/internal/manager"
	"router-lfexp/internal/selftest"
	"router-lfexp/internal/updater"
)

// handleQuickLogin returns the one-time website login URL for the signed-in
// router session (EZ user center auto sign-in). redirect is fixed server-side
// to dashboard; the browser never supplies a redirect target.
func (s *Server) handleQuickLogin(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !s.sameOrigin(request) {
		writeError(writer, http.StatusForbidden, "origin_not_allowed")
		return
	}
	url, err := s.backend.QuickLogin(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"url": url})
}

// handleGuestConfig returns public site configuration for the login/register
// page. It does not require a session.
func (s *Server) handleGuestConfig(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	config, err := s.backend.GuestConfig(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, config)
}

// handleRegister creates a new panel account. The router session remains
// unbound; the caller should then log in through the normal login flow.
func (s *Server) handleRegister(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !s.sameOrigin(request) {
		writeError(writer, http.StatusForbidden, "origin_not_allowed")
		return
	}
	remoteIP := requestIP(request)
	if !s.limit.allow(remoteIP) {
		writeError(writer, http.StatusTooManyRequests, "too_many_login_attempts")
		return
	}
	var body struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		InviteCode string `json:"invite_code,omitempty"`
		EmailCode  string `json:"email_code,omitempty"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_register_request")
		return
	}
	if strings.TrimSpace(body.Email) == "" || len(body.Password) < 8 {
		writeError(writer, http.StatusBadRequest, "invalid_register_fields")
		return
	}
	if err := s.backend.Register(request.Context(), strings.TrimSpace(body.Email), body.Password, body.InviteCode, body.EmailCode); err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// handleForget resets the account password with an email verification code.
func (s *Server) handleForget(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !s.sameOrigin(request) {
		writeError(writer, http.StatusForbidden, "origin_not_allowed")
		return
	}
	if !s.limit.allow(requestIP(request)) {
		writeError(writer, http.StatusTooManyRequests, "too_many_login_attempts")
		return
	}
	var body struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		EmailCode string `json:"email_code"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_forget_request")
		return
	}
	if strings.TrimSpace(body.Email) == "" || len(body.Password) < 8 || strings.TrimSpace(body.EmailCode) == "" {
		writeError(writer, http.StatusBadRequest, "invalid_forget_fields")
		return
	}
	if err := s.backend.Forget(request.Context(), strings.TrimSpace(body.Email), body.Password, body.EmailCode); err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// handleSendEmailVerify requests a one-time verification code.
func (s *Server) handleSendEmailVerify(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !s.sameOrigin(request) {
		writeError(writer, http.StatusForbidden, "origin_not_allowed")
		return
	}
	if !s.limit.allow(requestIP(request)) {
		writeError(writer, http.StatusTooManyRequests, "too_many_login_attempts")
		return
	}
	var body struct {
		Email    string `json:"email"`
		IsForget bool   `json:"is_forget"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_verify_request")
		return
	}
	if strings.TrimSpace(body.Email) == "" {
		writeError(writer, http.StatusBadRequest, "invalid_verify_fields")
		return
	}
	if err := s.backend.SendEmailVerify(request.Context(), strings.TrimSpace(body.Email), body.IsForget); err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// handleOAuthStart returns the provider authorization URL. The redirect is the
// router-local /oauth/callback URL so the panel can send the browser back with
// auth_data in the query string.
func (s *Server) handleOAuthStart(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !s.sameOrigin(request) {
		writeError(writer, http.StatusForbidden, "origin_not_allowed")
		return
	}
	var body struct {
		Kind string `json:"kind"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_oauth_request")
		return
	}
	if strings.TrimSpace(body.Kind) == "" {
		body.Kind = "google"
	}
	redirect := "http://" + s.address + "/oauth/callback"
	authURL, err := s.backend.OAuthURL(request.Context(), body.Kind, redirect)
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"url": authURL})
}

// handleOAuthCallback receives the panel redirect after provider
// authorization. It shows a minimal confirmation page; the page JS then
// finishes the login through /api/oauth/finish with the captured auth_data.
func (s *Server) handleOAuthCallback(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet || request.URL.Path != "/oauth/callback" {
		http.NotFound(writer, request)
		return
	}
	authData := request.URL.Query().Get("auth_data")
	if authData == "" {
		authData = request.URL.Query().Get("token")
	}
	if authData == "" {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write([]byte(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>授权失败</title></head><body style="font-family:sans-serif;text-align:center;padding-top:80px"><h2>❌ 授权失败 / Authorization Failed</h2><p>未收到面板回调凭证，请返回管理页重试。</p></body></html>`))
		return
	}
	// The panel may include a base64url or URL-encoded auth_data; decode loses
	// tokens that contain '+' or '#', so pass the raw query value via the page.
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = writer.Write([]byte(oauthCallbackPage))
}

// handleOAuthFinish exchanges a captured OAuth auth_data for a router-bound
// session. It is a public endpoint (no prior session) because the callback
// arrives in a fresh browser tab.
func (s *Server) handleOAuthFinish(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !s.sameOrigin(request) && request.Header.Get("Origin") != "" {
		writeError(writer, http.StatusForbidden, "origin_not_allowed")
		return
	}
	var body struct {
		AuthData string `json:"auth_data"`
	}
	if err := decodeJSON(request, &body); err != nil || strings.TrimSpace(body.AuthData) == "" {
		writeError(writer, http.StatusBadRequest, "invalid_oauth_finish")
		return
	}
	email, err := s.backend.OAuthComplete(request.Context(), body.AuthData)
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	csrf, err := randomToken()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "session_creation_failed")
		return
	}
	token, err := randomToken()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "session_creation_failed")
		return
	}
	s.sessions.put(token, session{csrf: csrf, expires: time.Now().Add(sessionTTL)})
	http.SetCookie(writer, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionTTL / time.Second),
	})
	writeJSON(writer, http.StatusOK, map[string]any{"csrf_token": csrf, "email": email})
}

// handleServers returns the sanitized server list with unlock results.
func (s *Server) handleServers(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	servers, err := s.backend.Servers(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"servers": servers})
}

// handlePortalSection returns one sanitized user-center section (lightweight
// refresh path used by orders/traffic/devices/tickets views).
func (s *Server) handlePortalSection(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	name := request.URL.Query().Get("name")
	switch name {
	case "orders", "traffic", "checkins", "devices", "tickets":
	default:
		writeError(writer, http.StatusBadRequest, "invalid_section")
		return
	}
	data, err := s.backend.PortalSection(request.Context(), name)
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{name: data})
}

// handlePortalInvite returns the sanitized invite overview (codes + stat).
func (s *Server) handlePortalInvite(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	invite, err := s.backend.Invite(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"invite": invite})
}

// handleInviteDetails returns sanitized invitation registration records.
func (s *Server) handleInviteDetails(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	details, err := s.backend.InviteDetails(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"details": details})
}

// handleDevStatus reports the developer-mode configuration state.
func (s *Server) handleDevStatus(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	status, err := s.backend.DevModeStatus()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, status)
}

// handleDevVerify validates a developer-mode password.
func (s *Server) handleDevVerify(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !s.sameOrigin(request) {
		writeError(writer, http.StatusForbidden, "origin_not_allowed")
		return
	}
	if !s.limit.allow(requestIP(request)) {
		writeError(writer, http.StatusTooManyRequests, "too_many_login_attempts")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_dev_request")
		return
	}
	ok, err := s.backend.DevModeVerify(body.Password)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, publicManagerError(err))
		return
	}
	if !ok {
		writeError(writer, http.StatusForbidden, "invalid_dev_password")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// handleDevPassword sets a new developer-mode password. It sits behind
// requireSession (session + CSRF). When a custom password already exists, the
// caller must also present the current one: otherwise any LAN device holding
// the auto-resumed session could silently replace the second factor that
// strict-mode elevation relies on.
func (s *Server) handleDevPassword(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !s.sameOrigin(request) {
		writeError(writer, http.StatusForbidden, "origin_not_allowed")
		return
	}
	var body struct {
		Password    string `json:"password"`
		OldPassword string `json:"old_password,omitempty"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_dev_password")
		return
	}
	status, err := s.backend.DevModeStatus()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, publicManagerError(err))
		return
	}
	if status.HasPassword {
		if !s.limit.allow(requestIP(request)) {
			writeError(writer, http.StatusTooManyRequests, "too_many_login_attempts")
			return
		}
		ok, err := s.backend.DevModeVerify(body.OldPassword)
		if err != nil {
			writeError(writer, http.StatusInternalServerError, publicManagerError(err))
			return
		}
		if !ok {
			writeError(writer, http.StatusForbidden, "invalid_dev_password")
			return
		}
	}
	if err := s.backend.DevModeSetPassword(body.Password); err != nil {
		writeError(writer, http.StatusBadRequest, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// handleAdminPassword sets/replaces the strict-mode management verification
// password (the user's own second factor, independent of the developer
// password). Requires a session + CSRF (route-level). When a password already
// exists, the current one must be presented — a hijacked auto-resumed session
// must not silently replace the second factor.
func (s *Server) handleAdminPassword(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var body struct {
		Password    string `json:"password"`
		OldPassword string `json:"old_password,omitempty"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_admin_password_request")
		return
	}
	if err := s.backend.SetAdminPassword(body.Password, body.OldPassword); err != nil {
		writeError(writer, http.StatusBadRequest, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// handleBrandLogo serves the locally cached brand logo (packaged or downloaded)
// without exposing its filesystem path to the browser.
func (s *Server) handleBrandLogo(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	logo, err := s.backend.BrandLogo()
	if err != nil || len(logo) == 0 {
		http.NotFound(writer, request)
		return
	}
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Content-Type", http.DetectContentType(logo))
	_, _ = writer.Write(logo)
}

// brandLogoURL maps a stored logo (remote URL, local path, or empty) to a
// browser-usable value. Local files are served via /api/brand-logo.
func brandLogoURL(logo string) string {
	if logo == "" {
		return ""
	}
	if strings.HasPrefix(logo, "http://") || strings.HasPrefix(logo, "https://") {
		return logo
	}
	return "/api/brand-logo"
}

// handleMemSettings reads (GET) or updates (POST) the Go heap soft limits for
// the web and core processes. POST values are clamped to safe bounds before
// persisting; the web process re-tunes immediately, core applies on restart.
func (s *Server) handleMemSettings(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		// 保持原有扁平字段（旧前端直接读它们），额外带上：
		//   device — 这台设备的内存实情（用户据此选档位）
		//   core   — 内核当前实际生效的配额与闸门计数（内建治理的真实状态）
		tuning := s.backend.MemoryTuning()
		payload := map[string]any{
			"core_mem_limit_mb": tuning.CoreMemLimitMB,
			"core_gogc":         tuning.CoreGOGC,
			"web_mem_limit_mb":  tuning.WebMemLimitMB,
			"web_gogc":          tuning.WebGOGC,
		}
		if raw, err := s.backend.MemSnapshot(request.Context()); err == nil {
			var snapshot any
			if json.Unmarshal(raw, &snapshot) == nil {
				payload["core"] = snapshot
			}
		}
		writeJSON(writer, http.StatusOK, payload)
	case http.MethodPost:
		if !s.sameOrigin(request) {
			writeError(writer, http.StatusForbidden, "origin_not_allowed")
			return
		}
		var tuning manager.MemoryTuning
		if err := decodeJSON(request, &tuning); err != nil {
			writeError(writer, http.StatusBadRequest, "invalid_tuning")
			return
		}
		applied, err := s.backend.SetMemoryTuning(tuning)
		if err != nil {
			writeError(writer, http.StatusBadGateway, publicManagerError(err))
			return
		}
		writeJSON(writer, http.StatusOK, applied)
	default:
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}

// handleMemPreview 返回「天花板取 ceiling_mb 时的预计配额」，供前端做联动预览：
// 用户改天花板时能直接看到 nat / 隔离会话 / TCP 各层会变成多少。
//
// 预览与真正下发共用内核里同一套推导（memguard.deriveQuotas），所以预览值就是
// 启用后的实际值，不会出现"预览/实际"两套公式漂移。
func (s *Server) handleMemPreview(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	ceilingMB := 0
	if raw := strings.TrimSpace(request.URL.Query().Get("ceiling_mb")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			ceilingMB = parsed
		}
	}

	body, err := s.backend.MemPreview(request.Context(), ceilingMB)
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		writeError(writer, http.StatusBadGateway, "invalid_core_response")
		return
	}
	writeJSON(writer, http.StatusOK, payload)
}

// handleRestartCore restarts the supervised core process so persisted memory
// tuning (GOMEMLIMIT/GOGC) takes effect. The call blocks until the new core is
// up and the saved subscription re-applied; short timeout on the server side
// keeps the browser request from hanging indefinitely.
func (s *Server) handleRestartCore(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !s.sameOrigin(request) {
		writeError(writer, http.StatusForbidden, "origin_not_allowed")
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 30*time.Second)
	defer cancel()
	if err := s.backend.RestartCore(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "restart_core_failed: %v\n", err)
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

// handleUpdateApply 下载并执行安装脚本（一键更新），立即返回，进度由前端轮询
// /api/update/progress 获取。
//
// 地址不固定：请求体 url 优先（镜像站地址经常变更），缺省回落到面板下发的
// UpdateURL。真实性靠 key 控制保证 —— 脚本必须是配置密钥加密的发布包
// （internal/updater），明文或密钥不符一律拒绝，所以接受任意镜像地址是安全的。
func (s *Server) handleUpdateApply(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if s.updater == nil {
		writeError(writer, http.StatusServiceUnavailable, "update_unavailable")
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_update_request")
		return
	}
	source := strings.TrimSpace(body.URL)
	if source == "" {
		source = strings.TrimSpace(s.backend.Snapshot().UpdateURL)
	}
	if err := s.updater.Start(request.Context(), source); err != nil {
		writeError(writer, http.StatusBadRequest, publicUpdateError(err))
		return
	}
	writeJSON(writer, http.StatusOK, s.updater.Progress())
}

// handleUpdateProgress 返回最近一次更新的状态与输出尾部。安装脚本会重启本服务，
// 因此这里只要求已登录会话（不校验 CSRF）：重启后前端仍能读到最终结果。
func (s *Server) handleUpdateProgress(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if s.updater == nil {
		writeError(writer, http.StatusServiceUnavailable, "update_unavailable")
		return
	}
	writeJSON(writer, http.StatusOK, s.updater.Progress())
}

// updateRunning 随 /api/status 下发，页面刷新后前端能自动回到进度弹窗。
func (s *Server) updateRunning() bool {
	if s.updater == nil {
		return false
	}
	return s.updater.Running()
}

func publicUpdateError(err error) string {
	switch {
	case errors.Is(err, updater.ErrUpdateBusy):
		return "update_busy"
	case errors.Is(err, updater.ErrUpdateURLMissing):
		return "update_url_missing"
	case errors.Is(err, updater.ErrUpdateURLInvalid):
		return "update_url_invalid"
	case errors.Is(err, updater.ErrHTTPSRequired):
		return "update_https_required"
	default:
		return "update_failed"
	}
}

// handleSelfTestStart 启动一次设备自测（scripts/smoke-router.sh），立即返回，进度由
// 前端轮询 /api/selftest 获取。密码走环境变量交给脚本，不出现在命令行里。
func (s *Server) handleSelfTestStart(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if s.selftest == nil {
		writeError(writer, http.StatusServiceUnavailable, "selftest_unavailable")
		return
	}
	var body selftest.Options
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_selftest_request")
		return
	}
	if err := s.selftest.Start(request.Context(), body, "api"); err != nil {
		writeError(writer, http.StatusBadRequest, publicSelfTestError(err))
		return
	}
	writeJSON(writer, http.StatusOK, s.selftestProgress())
}

// handleSelfTestProgress 返回最近一次自测的状态与输出尾部。自测脚本可能重启本服务，
// 因此这里只要求已登录会话（不校验 CSRF）：重启后前端仍能读到最终结果。
func (s *Server) handleSelfTestProgress(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if s.selftest == nil {
		writeError(writer, http.StatusServiceUnavailable, "selftest_unavailable")
		return
	}
	writeJSON(writer, http.StatusOK, s.selftestProgress())
}

func (s *Server) selftestProgress() map[string]any {
	return map[string]any{"progress": s.selftest.Progress(), "result": s.selftest.Result()}
}

func publicSelfTestError(err error) string {
	switch {
	case errors.Is(err, selftest.ErrBusy):
		return "selftest_busy"
	case errors.Is(err, selftest.ErrLevelInvalid):
		return "selftest_level_invalid"
	case errors.Is(err, selftest.ErrHostRequired):
		return "selftest_host_required"
	case errors.Is(err, selftest.ErrCredentialsRequired):
		return "selftest_credentials_required"
	default:
		return "selftest_failed"
	}
}

// handleCloseStaleOnSwitch reads (GET) or updates (POST) the preference that
// decides whether switching a node also closes that policy group's already
// established connections. It only influences the router's own node switching;
// the core never closes connections on its own. No core restart is involved.
func (s *Server) handleCloseStaleOnSwitch(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, http.StatusOK, map[string]bool{"enabled": s.backend.CloseStaleOnSwitch()})
	case http.MethodPost:
		if !s.sameOrigin(request) {
			writeError(writer, http.StatusForbidden, "origin_not_allowed")
			return
		}
		// Pointer so an explicit false is distinguishable from a missing field.
		var body struct {
			Enabled *bool `json:"enabled"`
		}
		if err := decodeJSON(request, &body); err != nil || body.Enabled == nil {
			writeError(writer, http.StatusBadRequest, "invalid_close_stale_request")
			return
		}
		if err := s.backend.SetCloseStaleOnSwitch(*body.Enabled); err != nil {
			writeError(writer, http.StatusBadGateway, publicManagerError(err))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]bool{"enabled": s.backend.CloseStaleOnSwitch()})
	default:
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}

// handleLocalHosts reads (GET) or replaces (POST) the "domain -> LAN address"
// overrides written into the core "hosts" table. LAN devices already have
// udp/tcp 53 redirected into the core DNS, so these overrides take effect even
// when a device is configured with a public resolver (DoH/DoT excepted). No
// core restart is involved: the manager re-applies the config over the private
// core socket.
func (s *Server) handleLocalHosts(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, http.StatusOK, map[string]any{"hosts": s.backend.LocalHosts()})
	case http.MethodPost:
		if !s.sameOrigin(request) {
			writeError(writer, http.StatusForbidden, "origin_not_allowed")
			return
		}
		var body struct {
			Hosts map[string]string `json:"hosts"`
		}
		if err := decodeJSON(request, &body); err != nil || body.Hosts == nil {
			writeError(writer, http.StatusBadRequest, "invalid_local_hosts_request")
			return
		}
		if err := s.backend.SetLocalHosts(request.Context(), body.Hosts); err != nil {
			writeError(writer, http.StatusBadGateway, publicManagerError(err))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"hosts": s.backend.LocalHosts()})
	default:
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}

// handleSessionShare reads (GET) or updates (POST) the TCP session-sharing
// quota. Sharing lets one core session carry several proxied streams, which
// cuts how many TCP sessions the router opens towards the nodes; limit=0 turns
// it back off (one stream per session, the historical behaviour).
//
// The core applies it to streams opened afterwards, so the switch is
// reversible at any time and never requires a core restart. memguard may raise
// the quota on its own when memory pressure climbs, so this is the idle-time
// default rather than a hard lock.
func (s *Server) handleSessionShare(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		share, err := s.backend.SessionShare(request.Context())
		if err != nil {
			writeError(writer, http.StatusBadGateway, publicManagerError(err))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{
			"enabled":    share.Limit > 0,
			"limit":      share.Limit,
			"up-limit":   share.UpLimit,
			"up-streams": share.UpStreams,
		})
	case http.MethodPost:
		if !s.sameOrigin(request) {
			writeError(writer, http.StatusForbidden, "origin_not_allowed")
			return
		}
		// Pointer so an explicit 0 (turn sharing off) is distinguishable from a
		// missing field.
		var body struct {
			Limit     *int `json:"limit"`
			UpStreams *int `json:"up-streams"`
		}
		if err := decodeJSON(request, &body); err != nil || body.Limit == nil {
			writeError(writer, http.StatusBadRequest, "invalid_session_share_request")
			return
		}
		if *body.Limit < 0 {
			writeError(writer, http.StatusBadRequest, "invalid_session_share_request")
			return
		}
		if body.UpStreams != nil && *body.UpStreams < 0 {
			writeError(writer, http.StatusBadRequest, "invalid_session_share_request")
			return
		}
		var upStreams []int
		if body.UpStreams != nil {
			upStreams = []int{*body.UpStreams}
		}
		share, err := s.backend.SetSessionShareLimit(request.Context(), *body.Limit, upStreams...)
		if err != nil {
			writeError(writer, http.StatusBadGateway, publicManagerError(err))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{
			"enabled":    share.Limit > 0,
			"limit":      share.Limit,
			"up-limit":   share.UpLimit,
			"up-streams": share.UpStreams,
		})
	default:
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}

// handleGeoMode reads (GET) or updates (POST) the geo database mode
// (full|lite). The change takes effect on the next core restart, which the UI
// triggers through /api/dev/restart-core.
func (s *Server) handleGeoMode(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, http.StatusOK, map[string]string{"mode": s.backend.GeoMode()})
	case http.MethodPost:
		if !s.sameOrigin(request) {
			writeError(writer, http.StatusForbidden, "origin_not_allowed")
			return
		}
		var body struct {
			Mode string `json:"mode"`
		}
		if err := decodeJSON(request, &body); err != nil {
			writeError(writer, http.StatusBadRequest, "invalid_geo_mode")
			return
		}
		if err := s.backend.SetGeoMode(body.Mode); err != nil {
			writeError(writer, http.StatusBadGateway, publicManagerError(err))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]string{"mode": s.backend.GeoMode()})
	default:
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}
