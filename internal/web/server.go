// Package web exposes the Router LFExp LAN management API. The browser never
// receives Mihomo controller credentials, encrypted state, or panel secrets.
package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"router-lfexp/internal/controller"
	"router-lfexp/internal/devmode"
	"router-lfexp/internal/firewall"
	"router-lfexp/internal/lanaddr"
	"router-lfexp/internal/manager"
	"router-lfexp/internal/selftest"
	"router-lfexp/internal/state"
	"router-lfexp/internal/telemetry"
	"router-lfexp/internal/updater"
	"router-lfexp/internal/v2board"

	qrcode "github.com/skip2/go-qrcode"
)

const (
	sessionCookie = "router_lfexp_session"
	// sessionTTL 是浏览器会话的有效期。每个浏览器各自持有 cookie，服务端只用
	// 它判断这次请求是否已登录；不再按「局域网账号在线」给陌生浏览器补发会话。
	sessionTTL  = 30 * 24 * time.Hour
	maxBodySize = 8 << 10
	// elevationTTL 是一次管理验证密码二次验证的有效期：通过后这段时间内的敏感
	// 操作免重复输入（前端提示与后端一致）。
	elevationTTL = 10 * time.Minute
)

// Backend is the minimal Router LFExp management surface used by the LAN API.
type Backend interface {
	Snapshot() manager.Snapshot
	Login(context.Context, string, string, *bool) (int64, error)
	RefreshSubscription(context.Context) error
	ApplySaved(context.Context, string) error
	SetProxyEnabled(context.Context, bool) error
	SetProxyScope(context.Context, bool, bool, bool) error
	ProxyScope() (bool, bool, error)
	SetCommonPortsOnly(context.Context, bool) error
	CommonPortsOnly() (bool, error)
	SetClientPolicy(context.Context, []string, []string) error
	ClientPolicy() ([]string, []string, error)
	SetP2PUDPThreshold(context.Context, int) error
	P2PUDPThreshold() (int, error)
	Ports() map[string]uint16
	Logout(context.Context) error
	ControllerStatus(context.Context) controller.Status
	Groups(context.Context) ([]controller.Group, error)
	SetProxy(context.Context, string, string) error
	Delay(context.Context, string) (uint16, error)
	Telemetry() telemetry.Snapshot
	PortalOverview(context.Context) (v2board.PortalOverview, error)
	PortalShop(context.Context) (v2board.PortalOverview, error)
	PortalPlans(context.Context) ([]map[string]any, error)
	PortalUserBrief(context.Context) (v2board.PortalOverview, error)
	PortalTelegram(context.Context) (map[string]any, error)
	UploadTicketImage(context.Context, string, []byte) (string, error)
	PortalSubscription(context.Context) (map[string]any, error)
	PortalSection(context.Context, string) (any, error)
	PortalAction(context.Context, v2board.PortalAction) (any, error)
	PortalOrderStatus(context.Context, string) (v2board.OrderStatus, error)
	PortalTicket(context.Context, int) (v2board.TicketDetail, error)
	QuickLogin(context.Context) (string, error)
	GuestConfig(context.Context) (*v2board.GuestConfig, error)
	Register(context.Context, string, string, string, string) error
	Forget(context.Context, string, string, string) error
	SendEmailVerify(context.Context, string, bool) error
	OAuthURL(context.Context, string, string) (string, error)
	OAuthComplete(context.Context, string) (string, error)
	Servers(context.Context) ([]v2board.ServerUnlock, error)
	Invite(context.Context) (map[string]any, error)
	InviteDetails(context.Context) ([]v2board.InviteDetail, error)
	ChatwootConfig() map[string]any
	SiteRoot(context.Context) string
	DevModeVerify(string) (bool, error)
	DevModeSetPassword(string) error
	DevModeStatus() (devmode.ConfigDocument, error)
	BrandLogo() ([]byte, error)
	MemoryTuning() manager.MemoryTuning
	SetMemoryTuning(manager.MemoryTuning) (manager.MemoryTuning, error)
	// MemSnapshot/MemPreview 透传内核的内存治理查询（含联动预览）
	MemSnapshot(context.Context) (json.RawMessage, error)
	MemPreview(context.Context, int) (json.RawMessage, error)
	RestartCore(context.Context) error
	GeoMode() string
	SetGeoMode(string) error
	// StrictMode 控制「敏感操作二次验证」：开启后更新/账户操作/退出登录等
	// 端点在会话 + CSRF 之上还要求管理验证密码（见 requireElevated）。该密码
	// 由使用者自己设置（adminpass），与验证模式的密码相互独立。
	StrictMode() bool
	SetStrictMode(bool) error
	AdminPasswordStatus() (bool, error)
	SetAdminPassword(password, current string) error
	VerifyAdminPassword(password string) (bool, error)
	// CloseStaleOnSwitch 控制「切换节点后是否立即断开该组旧连接」
	CloseStaleOnSwitch() bool
	SetCloseStaleOnSwitch(bool) error
	// LocalHosts 是面板里配置的「域名 → 局域网地址」覆盖表（写进内核 hosts，
	// 配合 LAN DNS 重定向让局域网设备用域名访问路由/内网服务）。
	LocalHosts() map[string]string
	SetLocalHosts(context.Context, map[string]string) error
	// SessionShare 控制「TCP 会话共享（一会话多流）」的额度；limit=0 为关闭。
	// 内核热生效，只影响之后建立的流。
	SessionShare(context.Context) (controller.SessionShare, error)
	SetSessionShareLimit(context.Context, int, ...int) (controller.SessionShare, error)
}

// Options controls the direct-LAN HTTP listener selected by the user.
type Options struct {
	ListenAddress string
	Port          uint16
	Backend       Backend
	// Updater 执行面板下发的安装脚本；为空时更新接口返回 update_unavailable。
	Updater *updater.Runner
	// SelfTest 执行设备自测脚本（scripts/smoke-router.sh）；为空时自测接口返回
	// selftest_unavailable。
	SelfTest *selftest.Runner
	// SessionFile 非空时把浏览器会话落盘（0600），服务更新/重启后同一浏览器
	// 仍保持登录；为空则只在内存里。
	SessionFile string
}

// Server owns the HTTP listener and ephemeral browser sessions.
type Server struct {
	backend    Backend
	updater    *updater.Runner
	selftest   *selftest.Runner
	address    string
	listener   net.Listener
	http       *http.Server
	sessions   sessionStore
	limit      loginLimiter
	actions    actionStore
	elevations elevationStore
}

// elevationStore 记录「哪个会话在何时通过了二次验证」。键是会话 token，
// 只存过期时间，绝不存密码本身。
type elevationStore struct {
	mu     sync.Mutex
	values map[string]time.Time
}

func (s *Server) markElevated(token string) {
	now := time.Now()
	s.elevations.mu.Lock()
	defer s.elevations.mu.Unlock()
	if s.elevations.values == nil {
		s.elevations.values = map[string]time.Time{}
	}
	for key, expires := range s.elevations.values {
		if !expires.After(now) {
			delete(s.elevations.values, key)
		}
	}
	s.elevations.values[token] = now.Add(elevationTTL)
}

func (s *Server) isElevated(token string) bool {
	now := time.Now()
	s.elevations.mu.Lock()
	defer s.elevations.mu.Unlock()
	expires, ok := s.elevations.values[token]
	if !ok {
		return false
	}
	if !expires.After(now) {
		delete(s.elevations.values, token)
		return false
	}
	return true
}

type session struct {
	csrf    string
	expires time.Time
	// loginExpiresAt mirrors the panel auth expiry (Unix seconds) so the UI
	// can auto sign-out when the public/private device session lapses.
	loginExpiresAt int64
}

// persistedSession is the on-disk form of session (the live type keeps its
// fields unexported so no handler can serialize it by accident).
type persistedSession struct {
	CSRF           string    `json:"csrf"`
	Expires        time.Time `json:"expires"`
	LoginExpiresAt int64     `json:"login_expires_at,omitempty"`
}

type sessionStore struct {
	mu     sync.Mutex
	values map[string]session
	// path 非空时把会话落盘（0600），服务更新/重启后浏览器不必重新登录。
	path string
}

type loginLimiter struct {
	mu      sync.Mutex
	attempt map[string][]time.Time
}

type actionEntry struct {
	done    chan struct{}
	result  any
	err     error
	expires time.Time
}

type actionStore struct {
	mu     sync.Mutex
	values map[string]*actionEntry
}

// Start binds only the supplied LAN IPv4 address and starts serving in the
// background. There is no wildcard or WAN binding fallback.
func Start(options Options) (*Server, error) {
	if options.Backend == nil || options.ListenAddress == "" || options.Port == 0 {
		return nil, errors.New("web: LAN address, port, and backend are required")
	}
	address := net.JoinHostPort(options.ListenAddress, fmt.Sprintf("%d", options.Port))
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return nil, fmt.Errorf("web: bind LAN HTTP listener: %w", err)
	}
	server := &Server{
		backend:  options.Backend,
		updater:  options.Updater,
		selftest: options.SelfTest,
		address:  address,
		listener: listener,
		sessions: sessionStore{values: map[string]session{}, path: options.SessionFile},
		limit:    loginLimiter{attempt: map[string][]time.Time{}},
		actions:  actionStore{values: map[string]*actionEntry{}},
	}
	server.sessions.load()
	mux := http.NewServeMux()
	mux.HandleFunc("/", server.handleIndex)
	mux.HandleFunc("/api/status", server.handleStatus)
	mux.HandleFunc("/api/login", server.handleLogin)
	mux.HandleFunc("/api/refresh", server.requireSession(server.handleRefresh))
	mux.HandleFunc("/api/mode", server.requireSession(server.handleMode))
	mux.HandleFunc("/api/proxy-enabled", server.requireSession(server.handleProxyEnabled))
	mux.HandleFunc("/api/common-ports-only", server.requireSession(server.handleCommonPortsOnly))
	mux.HandleFunc("/api/clients", server.requireAuthenticated(server.handleClients))
	mux.HandleFunc("/api/client-policy", server.requireSession(server.handleClientPolicy))
	mux.HandleFunc("/api/p2p-threshold", server.requireSession(server.handleP2PThreshold))
	mux.HandleFunc("/api/logout", server.requireSession(server.requireElevated(server.handleLogout)))
	mux.HandleFunc("/api/groups", server.requireAuthenticated(server.handleGroups))
	mux.HandleFunc("/api/proxy", server.requireSession(server.handleProxy))
	mux.HandleFunc("/api/delay", server.requireSession(server.handleDelay))
	mux.HandleFunc("/api/telemetry", server.requireAuthenticated(server.handleTelemetry))
	mux.HandleFunc("/api/network-info", server.requireAuthenticated(server.handleNetworkInfo))
	mux.HandleFunc("/api/network-detect", server.requireAuthenticated(server.handleNetworkDetect))
	mux.HandleFunc("/api/connectivity", server.requireAuthenticated(server.handleConnectivity))
	mux.HandleFunc("/api/resources", server.requireAuthenticated(server.handleResources))
	mux.HandleFunc("/api/portal/overview", server.requireAuthenticated(server.handlePortalOverview))
	mux.HandleFunc("/api/portal/shop", server.requireAuthenticated(server.handlePortalShop))
	mux.HandleFunc("/api/portal/plans", server.requireAuthenticated(server.handlePortalPlans))
	mux.HandleFunc("/api/portal/user-brief", server.requireAuthenticated(server.handlePortalUserBrief))
	mux.HandleFunc("/api/portal/telegram", server.requireAuthenticated(server.handlePortalTelegram))
	mux.HandleFunc("/api/portal/ticket-upload", server.requireSession(server.handleTicketUpload))
	mux.HandleFunc("/api/portal/subscription", server.requireAuthenticated(server.handlePortalSubscription))
	mux.HandleFunc("/api/portal/action", server.requireSession(server.requireElevated(server.handlePortalAction)))
	mux.HandleFunc("/api/portal/section", server.requireAuthenticated(server.handlePortalSection))
	mux.HandleFunc("/api/portal/order-status", server.requireSession(server.handlePortalOrderStatus))
	mux.HandleFunc("/api/portal/ticket", server.requireAuthenticated(server.handlePortalTicket))
	mux.HandleFunc("/api/quick-login", server.requireAuthenticated(server.handleQuickLogin))
	mux.HandleFunc("/api/guest-config", server.handleGuestConfig)
	mux.HandleFunc("/api/register", server.handleRegister)
	mux.HandleFunc("/api/forget", server.handleForget)
	mux.HandleFunc("/api/send-email-verify", server.handleSendEmailVerify)
	mux.HandleFunc("/api/oauth/start", server.handleOAuthStart)
	mux.HandleFunc("/oauth/callback", server.handleOAuthCallback)
	mux.HandleFunc("/api/oauth/finish", server.handleOAuthFinish)
	mux.HandleFunc("/api/chatwoot/open", server.requireSession(server.handleChatwootOpen))
	mux.HandleFunc("/api/servers", server.requireAuthenticated(server.handleServers))
	mux.HandleFunc("/api/portal/invite", server.requireAuthenticated(server.handlePortalInvite))
	mux.HandleFunc("/api/invite-details", server.requireAuthenticated(server.handleInviteDetails))
	mux.HandleFunc("/api/dev/status", server.handleDevStatus)
	mux.HandleFunc("/api/dev/verify", server.handleDevVerify)
	// 设置/修改验证密码必须有会话 + CSRF：它保护的是验证模式入口，
	// 不能让局域网内未鉴权的请求随意覆盖。已有自定义密码时还要求验证旧密码。
	mux.HandleFunc("/api/dev/password", server.requireSession(server.handleDevPassword))
	mux.HandleFunc("/api/mem-settings", server.requireAuthenticated(server.handleMemSettings))
	mux.HandleFunc("/api/mem-preview", server.requireAuthenticated(server.handleMemPreview))
	mux.HandleFunc("/api/geo-mode", server.requireAuthenticated(server.handleGeoMode))
	// 严格模式开关：读取要求已登录会话；开启要求已设置管理验证密码，关闭则
	// 被视为敏感操作（不能让持自动会话的设备随意解除二次验证）。
	mux.HandleFunc("/api/strict-mode", server.handleStrictMode)
	// 管理验证密码（严格模式第二因子）：会话 + CSRF；已设置时替换须验证旧密码。
	mux.HandleFunc("/api/admin/password", server.requireSession(server.handleAdminPassword))
	mux.HandleFunc("/api/close-stale-on-switch", server.requireAuthenticated(server.handleCloseStaleOnSwitch))
	mux.HandleFunc("/api/local-hosts", server.requireAuthenticated(server.handleLocalHosts))
	mux.HandleFunc("/api/session-share", server.requireAuthenticated(server.handleSessionShare))
	// 以下为严格模式覆盖的敏感端点：会话 + CSRF 之外，严格模式开启时还要求
	// 二次验证（管理验证密码，10 分钟内免重复输入）。
	mux.HandleFunc("/api/dev/restart-core", server.requireSession(server.requireElevated(server.handleRestartCore)))
	// 一键更新：地址只取面板下发的 UpdateURL（浏览器传入值一律忽略），脚本
	// 须经 Ed25519 前置验签后才执行。进度接口只要求已登录会话（不校验 CSRF），
	// 因为安装脚本会重启本服务，会话可能刚失效。
	mux.HandleFunc("/api/update/apply", server.requireSession(server.requireElevated(server.handleUpdateApply)))
	mux.HandleFunc("/api/update/progress", server.requireAuthenticated(server.handleUpdateProgress))
	// 设备自测：启动需要 CSRF 会话（严格模式下另有二次验证）；查询进度只要求
	// 已登录会话，理由同 update/progress。
	mux.HandleFunc("/api/selftest/start", server.requireSession(server.requireElevated(server.handleSelfTestStart)))
	mux.HandleFunc("/api/selftest", server.requireAuthenticated(server.handleSelfTestProgress))
	mux.HandleFunc("/api/brand-logo", server.handleBrandLogo)
	mux.HandleFunc("/favicon.ico", server.handleBrandLogo)
	server.http = &http.Server{
		Handler:           server.securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() { _ = server.http.Serve(listener) }()
	return server, nil
}

// Close stops the direct LAN HTTP listener. Saved browser sessions stay on
// disk so a restart (an update, a core restart) does not sign every browser out.
func (s *Server) Close(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

// Address returns the exact LAN bind address and port.
func (s *Server) Address() string { return s.address }

func (s *Server) handleIndex(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/" || request.Method != http.MethodGet {
		http.NotFound(writer, request)
		return
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(writer, flclashHTML)
}

func (s *Server) handleStatus(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	snapshot := s.backend.Snapshot()
	controllerStatus := s.backend.ControllerStatus(request.Context())
	// 每个浏览器各自保存登录状态：只有携带有效会话 cookie 的请求才算登录，
	// 不再因为「面板账号仍在线」给陌生浏览器自动补发会话（那等于整个局域网免密）。
	sessionOK := false
	csrf := ""
	loginExpiresAt := int64(0)
	if cookie, err := request.Cookie(sessionCookie); err == nil {
		if current, ok := s.sessions.get(cookie.Value); ok {
			sessionOK = true
			csrf = current.csrf
			loginExpiresAt = current.loginExpiresAt
		}
	}
	// The P2P protection switch rides along in the status payload so the
	// dashboard renders it without an extra round trip; a backend error falls
	// back to the safe default (on).
	commonPortsOnly := true
	if value, err := s.backend.CommonPortsOnly(); err == nil {
		commonPortsOnly = value
	}
	result := map[string]any{
		"site_ready":   snapshot.SiteReady,
		"site_name":    snapshot.SiteName,
		"site_name_zh": snapshot.SiteNameZh,
		"site_logo":    brandLogoURL(snapshot.SiteLogo),
		"logged_in":    sessionOK && snapshot.LoggedIn,
		// 绑定邮箱只发给持会话的请求：/api/status 本身无需会话即可访问，
		// 账号身份没必要广播给同一局域网里的所有设备。
		"proxy_enabled":           snapshot.ProxyEnabled,
		"proxy_ipv4":              snapshot.ProxyIPv4,
		"proxy_ipv6":              snapshot.ProxyIPv6,
		"outbound_mode":           snapshot.OutboundMode,
		"subscription_at":         snapshot.SubscriptionAt,
		"subscription_refreshing": snapshot.SubscriptionRefreshing,
		"subscription_error":      snapshot.SubscriptionError,
		"auth_expires_at":         loginExpiresAt,
		"force_update":            snapshot.ForceUpdate,
		"minimum_version":         snapshot.MinimumVersion, "version": snapshot.ProductVersion, "core_reachable": controllerStatus.Reachable,
		// 更新提示：面板 getVersion 给出的最新版本与升级包地址。
		"latest_version":           snapshot.LatestVersion,
		"update_available":         snapshot.UpdateAvailable,
		"update_url":               snapshot.UpdateURL,
		"update_running":           s.updateRunning(),
		"core_version":             controllerStatus.Version,
		"upload":                   snapshot.Upload,
		"download":                 snapshot.Download,
		"total":                    snapshot.Total,
		"remaining":                remaining(snapshot),
		"expire":                   snapshot.Expire,
		"reset_day":                snapshot.ResetDay,
		"min_latency_threshold_ms": snapshot.MinLatencyThresholdMs,
		"latency_reduction_pct":    snapshot.LatencyReductionPct,
		"ports":                    s.backend.Ports(),
		"common_ports_only":        commonPortsOnly,
	}
	if sessionOK && csrf != "" {
		result["csrf_token"] = csrf
		result["bound_email"] = snapshot.BoundEmail
	}
	writeJSON(writer, http.StatusOK, result)
}

func (s *Server) handleProxyEnabled(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var body struct {
		Enabled bool  `json:"enabled"`
		IPv4    *bool `json:"ipv4"`
		IPv6    *bool `json:"ipv6"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_proxy_state")
		return
	}
	// Backward compatible: when ipv4/ipv6 are omitted, keep the current scope
	// (default both on for legacy clients).
	ipv4, ipv6, err := s.backend.ProxyScope()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "proxy_scope_unavailable")
		return
	}
	if body.IPv4 != nil {
		ipv4 = *body.IPv4
	}
	if body.IPv6 != nil {
		ipv6 = *body.IPv6
	}
	if err := s.backend.SetProxyScope(request.Context(), body.Enabled, ipv4, ipv6); err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, s.backend.Snapshot())
}

// handleCommonPortsOnly reads or updates the "only proxy common ports" switch
// (the P2P protection). Session + CSRF are enforced by requireSession.
func (s *Server) handleCommonPortsOnly(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSON(request, &body); err != nil || body.Enabled == nil {
		writeError(writer, http.StatusBadRequest, "invalid_common_ports_only")
		return
	}
	if err := s.backend.SetCommonPortsOnly(request.Context(), *body.Enabled); err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, s.backend.Snapshot())
}

// clientRow is one LAN device with the policy that applies to it right now.
type clientRow struct {
	IP        string `json:"ip"`
	MAC       string `json:"mac"`
	Iface     string `json:"iface"`
	State     string `json:"state"`
	Effective string `json:"effective"`
}

// handleClients returns the devices the kernel knows about together with the
// saved policy, so the device manager renders from one round trip.
func (s *Server) handleClients(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	allow, block, err := s.backend.ClientPolicy()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, publicManagerError(err))
		return
	}
	threshold, err := s.backend.P2PUDPThreshold()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, publicManagerError(err))
		return
	}
	policy, _ := firewall.ParseClientPolicy(allow, block)
	rows := []clientRow{}
	for _, neighbor := range lanaddr.Neighbors() {
		rows = append(rows, clientRow{
			IP: neighbor.IP, MAC: neighbor.MAC, Iface: neighbor.Iface,
			State:     policy.DeviceState(neighbor.IP, neighbor.MAC),
			Effective: policy.EffectiveState(neighbor.IP, neighbor.MAC),
		})
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"clients":           rows,
		"allow":             allow,
		"block":             block,
		"allow_active":      policy.AllowActive(),
		"p2p_threshold":     threshold,
		"default_threshold": firewall.DefaultP2PUDPThreshold,
	})
}

// handleClientPolicy saves the device allow/block lists. Both entries accept
// IPv4/IPv6 addresses, CIDRs and MAC addresses (a MAC covers both families).
func (s *Server) handleClientPolicy(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var body struct {
		Allow []string `json:"allow"`
		Block []string `json:"block"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_client_policy")
		return
	}
	if err := s.backend.SetClientPolicy(request.Context(), body.Allow, body.Block); err != nil {
		writeError(writer, http.StatusBadRequest, publicManagerError(err))
		return
	}
	// Return what was actually persisted (entries are normalised and deduped).
	allow, block, err := s.backend.ClientPolicy()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"allow": allow, "block": block})
}

// handleP2PThreshold saves the per-device UDP concurrency threshold (0 = off).
func (s *Server) handleP2PThreshold(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var body struct {
		Threshold *int `json:"threshold"`
	}
	if err := decodeJSON(request, &body); err != nil || body.Threshold == nil {
		writeError(writer, http.StatusBadRequest, "invalid_p2p_threshold")
		return
	}
	if err := s.backend.SetP2PUDPThreshold(request.Context(), *body.Threshold); err != nil {
		writeError(writer, http.StatusBadRequest, publicManagerError(err))
		return
	}
	threshold, err := s.backend.P2PUDPThreshold()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"threshold": threshold})
}

func (s *Server) handleTelemetry(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	result := s.backend.Telemetry()
	// Live quota/proxy state rides along so the dashboard cards update in
	// real time without extra status polling.
	snapshot := s.backend.Snapshot()
	result.Status = map[string]any{
		"proxy_enabled": snapshot.ProxyEnabled,
		"proxy_ipv4":    snapshot.ProxyIPv4,
		"proxy_ipv6":    snapshot.ProxyIPv6,
		"outbound_mode": snapshot.OutboundMode,
		"upload":        snapshot.Upload,
		"download":      snapshot.Download,
		"total":         snapshot.Total,
		"remaining":     remaining(snapshot),
		"expire":        snapshot.Expire,
		"reset_day":     snapshot.ResetDay,
	}
	writeJSON(writer, http.StatusOK, result)
}

func (s *Server) handlePortalOverview(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	overview, err := s.backend.PortalOverview(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, overview)
}

// handlePortalShop returns only the shop sections (plans/payment methods/
// coupons/orders) plus the live subscription, so the plan store renders
// immediately without waiting for the full user center.
func (s *Server) handlePortalShop(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	shop, err := s.backend.PortalShop(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, shop)
}

// handlePortalPlans returns only the plan list so the shop renders after one
// fast panel call (FlClash SiteApi.plans equivalent).
func (s *Server) handlePortalPlans(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	plans, err := s.backend.PortalPlans(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"plans": plans})
}

// handlePortalTelegram returns live Telegram bot/community config so the
// join-group dialog never depends on a stale or unloaded user center.
func (s *Server) handlePortalTelegram(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	config, err := s.backend.PortalTelegram(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, config)
}

// handlePortalUserBrief returns user info + live subscription only, matching
// FlClash UserCenterView._load (SiteApi.userInfo + getSubscribe).
func (s *Server) handlePortalUserBrief(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	brief, err := s.backend.PortalUserBrief(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, brief)
}

// handleTicketUpload accepts one multipart image and uploads it to the panel,
// returning its hosted URL so ticket messages can embed images inline.
func (s *Server) handleTicketUpload(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if err := request.ParseMultipartForm(20 << 20); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_upload")
		return
	}
	file, header, err := request.FormFile("file")
	if err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_upload")
		return
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, 20<<20))
	if err != nil || len(content) == 0 {
		writeError(writer, http.StatusBadRequest, "invalid_upload")
		return
	}
	filename := header.Filename
	if filename == "" {
		filename = "image.png"
	}
	url, err := s.backend.UploadTicketImage(request.Context(), filename, content)
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"url": url})
}

func (s *Server) handlePortalSubscription(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	subscription, err := s.backend.PortalSubscription(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, subscription)
}

func (s *Server) handlePortalAction(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var action v2board.PortalAction
	if err := decodeJSON(request, &action); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_portal_action")
		return
	}
	if !validRequestID(action.RequestID) {
		writeError(writer, http.StatusBadRequest, "invalid_request_id")
		return
	}
	cookie, _ := request.Cookie(sessionCookie)
	result, err := s.actions.do(request.Context(), cookie.Value+":"+action.RequestID, func() (any, error) {
		return s.backend.PortalAction(request.Context(), action)
	})
	if err != nil {
		if errors.Is(err, manager.ErrLocalLogoutRequired) {
			s.clearBrowserSessions(writer)
		}
		code := publicManagerError(err)
		if message := v2board.PublicMessage(err); message != "" {
			writeJSON(writer, http.StatusBadGateway, map[string]string{"error": code, "message": message})
			return
		}
		writeError(writer, http.StatusBadGateway, code)
		return
	}
	localLogout := false
	browserLogout := false
	if outcome, ok := result.(v2board.PortalActionOutcome); ok {
		result = outcome.Value
		localLogout = outcome.LocalLogout
		browserLogout = outcome.BrowserLogout
	}
	// checkout_order mirrors the panel response shape the Flutter client
	// consumes: {type, data}; https pay URLs are shipped as pay_url so the
	// browser can open them, weixin:// payloads carry a QR image.
	if payment, ok := result.(v2board.PaymentPresentation); ok {
		switch payment.Kind {
		case "paid":
			result = map[string]any{"type": -1, "data": true}
		case "qr":
			image, encodeErr := qrcode.Encode(payment.Payload, qrcode.Medium, 256)
			if encodeErr != nil {
				writeError(writer, http.StatusBadGateway, "payment_qr_failed")
				return
			}
			result = map[string]any{
				"type": 0,
				"qr":   "data:image/png;base64," + base64.StdEncoding.EncodeToString(image),
			}
		case "redirect":
			result = map[string]any{"type": 1, "data": payment.Payload, "pay_url": payment.Payload}
		default:
			result = map[string]any{"type": 0, "data": ""}
		}
	}
	if localLogout || browserLogout {
		s.clearBrowserSessions(writer)
	}
	writeJSON(writer, http.StatusOK, map[string]any{"result": result, "local_logout": localLogout, "browser_logout": browserLogout})
}

func (s *Server) handlePortalTicket(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	ticketID, err := strconv.Atoi(request.URL.Query().Get("id"))
	if err != nil || ticketID <= 0 {
		writeError(writer, http.StatusBadRequest, "invalid_ticket_id")
		return
	}
	detail, err := s.backend.PortalTicket(request.Context(), ticketID)
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}

func (s *Server) handlePortalOrderStatus(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var body struct {
		TradeNo string `json:"trade_no"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_order_status_request")
		return
	}
	status, err := s.backend.PortalOrderStatus(request.Context(), body.TradeNo)
	if err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, status)
}

func (s *Server) handleLogout(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	err := s.backend.Logout(request.Context())
	s.clearBrowserSessions(writer)
	if err != nil {
		writeError(writer, http.StatusBadGateway, "logout_failed")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) clearBrowserSessions(writer http.ResponseWriter) {
	s.sessions.clear()
	s.actions.clear()
	s.elevations.mu.Lock()
	s.elevations.values = map[string]time.Time{}
	s.elevations.mu.Unlock()
	http.SetCookie(writer, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

func (s *Server) handleGroups(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	groups, err := s.backend.Groups(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, "core_unavailable")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"groups": groups})
}

func (s *Server) handleProxy(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var body struct {
		Group string `json:"group"`
		Proxy string `json:"proxy"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_proxy_request")
		return
	}
	if err := s.backend.SetProxy(request.Context(), body.Group, body.Proxy); err != nil {
		writeError(writer, http.StatusBadRequest, "proxy_selection_failed")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDelay(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_delay_request")
		return
	}
	delay, err := s.backend.Delay(request.Context(), body.Name)
	if err != nil {
		writeError(writer, http.StatusBadGateway, "delay_test_failed")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]uint16{"delay": delay})
}

func (s *Server) requireAuthenticated(next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		cookie, err := request.Cookie(sessionCookie)
		if err != nil || !s.sessions.exists(cookie.Value) {
			writeError(writer, http.StatusUnauthorized, "session_required")
			return
		}
		next(writer, request)
	}
}

func (s *Server) handleLogin(writer http.ResponseWriter, request *http.Request) {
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
		Email         string `json:"email"`
		Password      string `json:"password"`
		PrivateDevice *bool  `json:"private_device"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_login_request")
		return
	}
	expiresAt, err := s.backend.Login(request.Context(), body.Email, body.Password, body.PrivateDevice)
	if err != nil {
		// Surface the real failure reason in the service log for support
		// (email is masked so credentials never reach the log).
		fmt.Fprintf(os.Stderr, "login_failed email=%s err=%v\n", maskEmail(body.Email), err)
		writeError(writer, http.StatusUnauthorized, publicManagerError(err))
		return
	}
	// 同一账号在复用窗口内重新登录时，manager 保留上一次抓取的订阅；此时不再
	// 后台下载，登录立即返回，界面沿用现有节点，也不会因为重建配置中断代理。
	// 没有可用订阅或订阅已超过窗口时才在后台拉取（FlClash 同款：不阻塞登录）。
	reused := s.subscriptionReusable()
	if !reused {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if err := s.backend.RefreshSubscription(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "login background subscription refresh failed: %v\n", err)
			}
		}()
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
	// The panel session may expire sooner than our browser cookie; the
	// effective expiry is the earlier of the two.
	cookieTTL := sessionTTL
	if expiresAt > 0 {
		remaining := time.Until(time.Unix(expiresAt, 0))
		if remaining > 0 && remaining < cookieTTL {
			cookieTTL = remaining
		} else if remaining <= 0 {
			expiresAt = 0
		}
	}
	s.sessions.put(token, session{csrf: csrf, expires: time.Now().Add(cookieTTL), loginExpiresAt: expiresAt})
	http.SetCookie(writer, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(cookieTTL / time.Second),
	})
	writeJSON(writer, http.StatusOK, map[string]any{"csrf_token": csrf, "expires_at": expiresAt, "subscription_reused": reused})
}

// subscriptionReusable reports whether the account already holds a subscription
// fetched inside state.SubscriptionReuseWindow, so a login must not download it
// again.
func (s *Server) subscriptionReusable() bool {
	snapshot := s.backend.Snapshot()
	if snapshot.SubscriptionAt <= 0 {
		return false
	}
	return time.Since(time.Unix(snapshot.SubscriptionAt, 0)) < state.SubscriptionReuseWindow
}

// handleChatwootOpen performs the Chatwoot widget bootstrap server-side (the
// widget host does not permit browser CORS), then returns the chat URL for the
// browser to open in a new tab with the signed-in user already bound.
func (s *Server) handleChatwootOpen(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	cfg := s.backend.ChatwootConfig()
	host := strings.TrimRight(fmt.Sprint(cfg["host"]), "/")
	token := fmt.Sprint(cfg["website_token"])
	if token == "" {
		token = fmt.Sprint(cfg["websiteToken"])
	}
	if host == "" || token == "" || host == "<nil>" {
		writeError(writer, http.StatusBadRequest, "support_not_configured")
		return
	}

	client := &http.Client{Timeout: 12 * time.Second}
	authToken := ""
	response, err := client.Get(host + "/widget?website_token=" + url.QueryEscape(token))
	if err == nil {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
		_ = response.Body.Close()
		marker := "window.authToken = '"
		if index := strings.Index(string(body), marker); index >= 0 {
			rest := string(body)[index+len(marker):]
			if end := strings.Index(rest, "'"); end > 0 {
				authToken = rest[:end]
			}
		}
	}

	if authToken != "" {
		if overview, overviewErr := s.backend.PortalOverview(request.Context()); overviewErr == nil {
			v2board.SetChatwootContact(client, host, token, authToken, overview)
		}
	}

	chatURL := host + "/widget?website_token=" + url.QueryEscape(token)
	if authToken != "" {
		chatURL += "&cw_conversation=" + url.QueryEscape(authToken)
	}
	writeJSON(writer, http.StatusOK, map[string]string{"url": chatURL})
}

func (s *Server) handleRefresh(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if err := s.backend.RefreshSubscription(request.Context()); err != nil {
		writeError(writer, http.StatusBadGateway, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, s.backend.Snapshot())
}

func (s *Server) handleMode(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_mode_request")
		return
	}
	if err := s.backend.ApplySaved(request.Context(), body.Mode); err != nil {
		writeError(writer, http.StatusBadRequest, publicManagerError(err))
		return
	}
	writeJSON(writer, http.StatusOK, s.backend.Snapshot())
}

// sessionAndCSRFValid 是 requireSession 的核心检查（sameOrigin + 会话存在 +
// CSRF 匹配），供中间件与非标准路由（handleStrictMode 的 POST 分支）复用。
func (s *Server) sessionAndCSRFValid(request *http.Request) bool {
	if !s.sameOrigin(request) {
		return false
	}
	cookie, err := request.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	current, ok := s.sessions.get(cookie.Value)
	return ok && subtle.ConstantTimeCompare([]byte(current.csrf), []byte(request.Header.Get("X-CSRF-Token"))) == 1
}

func (s *Server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if !s.sessionAndCSRFValid(request) {
			if _, err := request.Cookie(sessionCookie); err != nil {
				writeError(writer, http.StatusUnauthorized, "session_required")
			} else {
				writeError(writer, http.StatusForbidden, "invalid_session")
			}
			return
		}
		next(writer, request)
	}
}

// elevationFailure 是二次验证未通过时的结果（含要写回的错误码）。
type elevationFailure struct {
	status int
	code   string
}

// checkElevation 校验敏感操作的二次验证（严格模式关闭时直接通过）。开启时
// 依次检查：本会话 10 分钟内是否已验证 → 请求头 X-Verify-Password 现场验证。
// 第二因子是使用者自设的管理验证密码（adminpass），与验证模式的密码无关；
// 未设置时返回 verify_password_required，提示先在「安全设置」里设置。
func (s *Server) checkElevation(request *http.Request) *elevationFailure {
	if !s.backend.StrictMode() {
		return nil
	}
	cookie, _ := request.Cookie(sessionCookie)
	if cookie != nil && s.isElevated(cookie.Value) {
		return nil
	}
	password := request.Header.Get("X-Verify-Password")
	if password == "" {
		if has, err := s.backend.AdminPasswordStatus(); err == nil && !has {
			return &elevationFailure{status: http.StatusForbidden, code: "verify_password_required"}
		}
		return &elevationFailure{status: http.StatusForbidden, code: "elevation_required"}
	}
	if !s.limit.allow(requestIP(request)) {
		return &elevationFailure{status: http.StatusTooManyRequests, code: "too_many_login_attempts"}
	}
	ok, err := s.backend.VerifyAdminPassword(password)
	if err != nil {
		return &elevationFailure{status: http.StatusInternalServerError, code: publicManagerError(err)}
	}
	if !ok {
		return &elevationFailure{status: http.StatusForbidden, code: "invalid_verify_password"}
	}
	if cookie != nil {
		s.markElevated(cookie.Value)
	}
	return nil
}

// requireElevated 是 checkElevation 的中间件形态：失败即写错误响应并终止。
func (s *Server) requireElevated(next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if failure := s.checkElevation(request); failure != nil {
			writeError(writer, failure.status, failure.code)
			return
		}
		next(writer, request)
	}
}

// handleStrictMode 读取（GET，要求已登录会话）或切换（POST，会话 + CSRF）
// 严格模式。关闭严格模式本身是敏感操作：严格模式开启时必须先通过二次验证，
// 否则持自动会话的设备可以一步解除保护。
func (s *Server) handleStrictMode(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		cookie, err := request.Cookie(sessionCookie)
		if err != nil || !s.sessions.exists(cookie.Value) {
			writeError(writer, http.StatusUnauthorized, "session_required")
			return
		}
		hasPassword, statusErr := s.backend.AdminPasswordStatus()
		if statusErr != nil {
			writeError(writer, http.StatusInternalServerError, publicManagerError(statusErr))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]bool{"enabled": s.backend.StrictMode(), "has_password": hasPassword})
	case http.MethodPost:
		if !s.sessionAndCSRFValid(request) {
			writeError(writer, http.StatusForbidden, "invalid_session")
			return
		}
		body := struct {
			Enabled *bool `json:"enabled"`
		}{}
		if err := decodeJSON(request, &body); err != nil || body.Enabled == nil {
			writeError(writer, http.StatusBadRequest, "invalid_strict_mode_request")
			return
		}
		if *body.Enabled {
			// 开启前必须已设置管理验证密码：否则开启后没有任何可用的第二因子。
			has, statusErr := s.backend.AdminPasswordStatus()
			if statusErr != nil {
				writeError(writer, http.StatusInternalServerError, publicManagerError(statusErr))
				return
			}
			if !has {
				writeError(writer, http.StatusForbidden, "admin_password_required")
				return
			}
		} else {
			// 关闭严格模式本身是敏感操作：必须先通过二次验证。
			if failure := s.checkElevation(request); failure != nil {
				writeError(writer, failure.status, failure.code)
				return
			}
		}
		if err := s.backend.SetStrictMode(*body.Enabled); err != nil {
			writeError(writer, http.StatusBadGateway, publicManagerError(err))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]bool{"enabled": s.backend.StrictMode()})
	default:
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}

func (s *sessionStore) exists(token string) bool {
	_, ok := s.get(token)
	return ok
}

func (s *sessionStore) delete(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, token)
	s.persistLocked()
}

func (s *sessionStore) clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = map[string]session{}
	s.persistLocked()
}

func (s *actionStore) do(ctx context.Context, key string, run func() (any, error)) (any, error) {
	now := time.Now()
	s.mu.Lock()
	if s.values == nil {
		s.values = map[string]*actionEntry{}
	}
	for currentKey, entry := range s.values {
		if entry.done != nil && !entry.expires.After(now) {
			delete(s.values, currentKey)
		}
	}
	if entry, ok := s.values[key]; ok {
		done := entry.done
		s.mu.Unlock()
		select {
		case <-done:
			return entry.result, entry.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	entry := &actionEntry{done: make(chan struct{}), expires: now.Add(10 * time.Minute)}
	s.values[key] = entry
	s.mu.Unlock()

	entry.result, entry.err = run()
	close(entry.done)
	return entry.result, entry.err
}

func (s *actionStore) clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = map[string]*actionEntry{}
}

func validRequestID(value string) bool {
	if len(value) < 16 || len(value) > 128 {
		return false
	}
	for _, current := range value {
		if current >= 'a' && current <= 'z' || current >= 'A' && current <= 'Z' || current >= '0' && current <= '9' || current == '-' || current == '_' {
			continue
		}
		return false
	}
	return true
}

func (s *Server) sameOrigin(request *http.Request) bool {
	origin := request.Header.Get("Origin")
	if origin == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(origin), []byte("http://"+s.address)) == 1
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Cache-Control", "no-store")
		writer.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self' https:; base-uri 'none'; frame-ancestors 'none'")
		writer.Header().Set("Referrer-Policy", "no-referrer")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(writer, request)
	})
}

func (s *sessionStore) put(token string, value session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(time.Now())
	s.values[token] = value
	s.persistLocked()
}

// load restores sessions saved before a service restart, dropping expired ones.
func (s *sessionStore) load() {
	if s.path == "" {
		return
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var saved map[string]persistedSession
	if err := json.Unmarshal(data, &saved); err != nil {
		return
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, value := range saved {
		if value.Expires.After(now) {
			s.values[token] = session{csrf: value.CSRF, expires: value.Expires, loginExpiresAt: value.LoginExpiresAt}
		}
	}
}

// persistLocked writes the session map atomically with 0600 permissions. A
// write failure leaves the in-memory sessions working and only costs a
// re-login after restart.
func (s *sessionStore) persistLocked() {
	if s.path == "" {
		return
	}
	saved := make(map[string]persistedSession, len(s.values))
	for token, value := range s.values {
		saved[token] = persistedSession{CSRF: value.csrf, Expires: value.expires, LoginExpiresAt: value.loginExpiresAt}
	}
	data, err := json.Marshal(saved)
	if err != nil {
		return
	}
	temporary := s.path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(temporary, s.path)
}

func (s *sessionStore) get(token string) (session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(time.Now())
	value, ok := s.values[token]
	return value, ok
}

func (s *sessionStore) pruneLocked(now time.Time) {
	for token, value := range s.values {
		if !value.expires.After(now) {
			delete(s.values, token)
		}
	}
}

func (s *loginLimiter) allow(remoteIP string) bool {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := now.Add(-5 * time.Minute)
	values := s.attempt[remoteIP]
	kept := values[:0]
	for _, value := range values {
		if value.After(cutoff) {
			kept = append(kept, value)
		}
	}
	if len(kept) >= 5 {
		s.attempt[remoteIP] = kept
		return false
	}
	s.attempt[remoteIP] = append(kept, now)
	return true
}

func decodeJSON(request *http.Request, target any) error {
	request.Body = http.MaxBytesReader(nil, request.Body, maxBodySize)
	defer func() { _ = request.Body.Close() }()
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("multiple JSON values")
	}
	return nil
}

func requestIP(request *http.Request) string {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil || host == "" {
		return request.RemoteAddr
	}
	return host
}

func randomToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func writeError(writer http.ResponseWriter, status int, code string) {
	writeJSON(writer, status, map[string]string{"error": code})
}

// maskEmail keeps only the first two characters of the local part so support
// logs never contain a full address (b094d900 log redaction parity).
func maskEmail(email string) string {
	email = strings.TrimSpace(email)
	if email == "" {
		return "<empty>"
	}
	at := strings.IndexByte(email, '@')
	if at <= 0 {
		return email
	}
	local := email[:at]
	if len(local) <= 2 {
		return local + "***" + email[at:]
	}
	return local[:2] + "***" + email[at:]
}

func publicManagerError(err error) string {
	// 面板 abort_error 稳定错误码（docs/error-codes.md）透传，前端按码本地化
	var panelErr *v2board.PanelRejectedError
	if errors.As(err, &panelErr) && panelErr.Code != "" {
		return panelErr.Code
	}
	switch {
	case errors.Is(err, manager.ErrAccountBound):
		return "account_bound"
	case errors.Is(err, manager.ErrSiteMissing):
		return "site_not_initialized"
	case errors.Is(err, manager.ErrNotLoggedIn):
		return "login_required"
	case errors.Is(err, manager.ErrSubscriptionNotReady):
		// 订阅未就绪守卫（对齐 FlClash 桌面 851e7e24 的文案口径）：空订阅
		// 开代理会接管全屋流量，前端字典里这句与客户端逐字一致。
		return "subscription_not_ready"
	case errors.Is(err, manager.ErrLocalLogoutRequired):
		return "reauthentication_required"
	case errors.Is(err, v2board.ErrSessionExpired):
		// 门户前端字典里本来就有 session_required =「登录已过期，请重新登录」
		// （flclash_assets.go 的 ERR_ZH/ERR_EN），复用这个码前端零改动就说对了话；
		// 原先落到 invalid_credentials 会显示「邮箱或密码错误」。
		return "session_required"
	case errors.Is(err, v2board.ErrSubscribeLinkExpired):
		// 下一轮刷新自愈，不需要用户动作；只要求一次重试的提示，不谈凭证。
		return "operation_failed"
	case errors.Is(err, v2board.ErrForceUpdate):
		return "client_update_required"
	case errors.Is(err, v2board.ErrInvalidCredentials):
		return "invalid_credentials"
	default:
		return "operation_failed"
	}
}

func remaining(snapshot manager.Snapshot) int64 {
	used := snapshot.Upload + snapshot.Download
	if snapshot.Total <= 0 || used >= snapshot.Total {
		return 0
	}
	return snapshot.Total - used
}
