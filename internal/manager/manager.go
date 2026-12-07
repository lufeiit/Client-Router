// Package manager coordinates protected state, the v2board protocol, and
// in-memory configuration application for both CLI and LAN web callers.
package manager

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"router-lfexp/internal/adminpass"
	"router-lfexp/internal/clockcheck"
	"router-lfexp/internal/configbuilder"
	"router-lfexp/internal/controller"
	"router-lfexp/internal/coreclient"
	"router-lfexp/internal/device"
	"router-lfexp/internal/diag"
	"router-lfexp/internal/firewall"
	"router-lfexp/internal/notice"
	"router-lfexp/internal/pathguard"
	"router-lfexp/internal/safelog"
	"router-lfexp/internal/state"
	"router-lfexp/internal/v2board"
)

var (
	ErrAccountBound        = errors.New("manager: router is bound to another panel account")
	ErrSiteMissing         = errors.New("manager: remote site configuration is not initialized")
	ErrNotLoggedIn         = errors.New("manager: panel login is required")
	ErrLocalLogoutRequired = errors.New("manager: local browser logout is required")
	// ErrSubscriptionNotReady 表示「当前内存里没有一份可用来代理的订阅配置」：
	// 订阅从未拉到 / 拉到的是空订阅（没有任何策略组）/ 登出后尚未重新登录。
	// 此时开启透明代理会用空节点配置接管全屋流量，必须拒绝。
	// 对齐 FlClash「订阅未就绪时禁止开 VPN」防呆（桌面 commit 851e7e24）。
	// 注意判据不是「最近一次刷新是否成功」——会话失效时旧订阅要继续跑流量
	// （session_expiry_test 口径），只要内核里还有可用组就算就绪。
	ErrSubscriptionNotReady = errors.New("manager: subscription not ready")
)

// RuntimeOptions identifies local, non-persistent configuration delivery
// settings. It never contains final YAML or panel credentials.
type RuntimeOptions struct {
	CoreSocket     string
	CoreDataDir    string
	CertificateDir string
	Transparent    configbuilder.Options
	Controller     *controller.Client
	MixedPort      uint16
}

// Snapshot is the safe subset that may be returned to a LAN browser.
type Snapshot struct {
	BoundEmail     string `json:"bound_email"`
	SiteReady      bool   `json:"site_ready"`
	SiteName       string `json:"site_name"`
	SiteNameZh     string `json:"site_name_zh"`
	SiteLogo       string `json:"site_logo"`
	LoggedIn       bool   `json:"logged_in"`
	ProxyEnabled   bool   `json:"proxy_enabled"`
	ProxyIPv4      bool   `json:"proxy_ipv4"`
	ProxyIPv6      bool   `json:"proxy_ipv6"`
	OutboundMode   string `json:"outbound_mode"`
	SubscriptionAt int64  `json:"subscription_at"`
	// Live subscription refresh state for the login/refresh UI hint:
	// refreshing is true while a background fetch is in flight; error holds
	// the last failure reason (cleared on success).
	SubscriptionRefreshing bool   `json:"subscription_refreshing"`
	SubscriptionError      string `json:"subscription_error"`
	UserInfo               string `json:"user_info"`
	ForceUpdate            bool   `json:"force_update"`
	MinimumVersion         string `json:"minimum_version"`
	// LatestVersion/UpdateAvailable/UpdateURL drive the "有新版本" hint and the
	// download link; all three come from the panel's version table.
	LatestVersion   string `json:"latest_version"`
	UpdateAvailable bool   `json:"update_available"`
	UpdateURL       string `json:"update_url"`
	ProductVersion  string `json:"version"`
	Upload          int64  `json:"upload"`
	Download        int64  `json:"download"`
	Total           int64  `json:"total"`
	Expire          int64  `json:"expire"`
	ResetDay        int    `json:"reset_day"`
	// Latency display compression knobs from the remote site config
	// (FlClash minLatencyThresholdMs / latencyReductionPct).
	MinLatencyThresholdMs string `json:"min_latency_threshold_ms"`
	LatencyReductionPct   string `json:"latency_reduction_pct"`
}

// Manager serializes state-changing operations. It keeps secrets only in its
// encrypted Store and never returns auth_data, subscription keys, or ciphertext.
type Manager struct {
	mu            sync.Mutex
	store         *state.Store
	current       *state.RouterState
	loginRollback *state.RouterState
	client        *v2board.Client
	runtime       RuntimeOptions
	mixedPort     uint16
	// groupOrder keeps the policy-group names in the exact order shipped by
	// the panel subscription config so the UI mirrors the site ordering
	// (mihomo's /proxies map is unordered).
	groupOrder []string
	// subRefreshing/subLastErr are runtime-only (not persisted) so the web UI
	// can show "pulling subscription…" until the post-login background fetch
	// finishes, succeeds, or fails. Guarded by mu.
	subRefreshing bool
	subLastErr    string
	// runtimeProxyOff 是「用户偏好仍为开，但运行时摘除」的标志：内核重启、
	// 配置应用失败时只摘除本次运行的拦截，不改持久化的开关。否则失败路径
	// 会把 ProxyEnabled=false 写进 state，重启后也永久关掉。
	// Guarded by mu.
	runtimeProxyOff bool
	// portalOverview 缓存一次用户中心快照（portalOverviewTTL 内复用）：一次
	// overview 要向面板并发发十几个请求，低配设备上明显拖慢面板；数据变化
	// 频率低，登出/订阅刷新时主动失效。Guarded by mu.
	portalOverview   v2board.PortalOverview
	portalOverviewAt time.Time
	// apiProbe 缓存最近一轮 **API 地址**测活（apiProbeTTL 内、且地址集合完全相同才复用）：
	// 一次登录 + 第一轮刷订阅要对同一批地址发好几个请求，每次都重新并发探一遍太浪费，
	// 60s 足够覆盖「登录到第一次刷新」。Guarded by apiProbeMu —— **不是** mu：Login 是
	// 持着 mu 调 probeAPISites 的，复用同一把锁会自锁。
	apiProbeMu    sync.Mutex
	apiProbeBases []string
	apiProbeMS    map[string]int
	apiProbeAt    time.Time
	// verify 是严格模式的第二因子（用户自设的管理验证密码），与验证模式的密码
	// 独立；文件在受保护数据目录内，哈希存储。
	verify *adminpass.Store
}

// portalOverviewTTL 是用户中心快照的缓存时长。
const portalOverviewTTL = 30 * time.Second

// New opens the protected state store and loads its current encrypted state.
// RefreshClockOffset 校准本机时钟并把偏移下发给内核（LFExp 认证时间戳用）。
//
// 不改系统时钟；失败只记日志，不影响启动和订阅。设备时间正确时偏移接近 0，
// 内核行为与旧版完全一致。
func (m *Manager) RefreshClockOffset(ctx context.Context) {
	if m.runtime.Controller == nil {
		return
	}
	skew, err := clockcheck.Probe(ctx)
	if err != nil {
		return
	}
	applied, err := m.runtime.Controller.SetClockOffset(ctx, skew.Milliseconds())
	if err != nil {
		log.Printf("[clock] 下发时钟偏移失败: %v", err)
		return
	}
	log.Printf("[clock] 时钟偏移=%dms 内核生效=%dms", skew.Milliseconds(), applied)
}

func New(store *state.Store, client *v2board.Client, runtime RuntimeOptions) (*Manager, error) {
	if store == nil || client == nil {
		return nil, errors.New("manager: store and v2board client are required")
	}
	current, err := store.LoadOrInit()
	if err != nil {
		return nil, err
	}
	if runtime.CoreDataDir != "" {
		// tmp 模式（小闪存设备）把内核运行数据放 /tmp：它在受保护数据目录
		// 之外是有意为之，但仍走基础目录校验（绝对路径/项目自有/无符号
		// 链接），只跳过「必须是 dataDir 子目录」这一条。
		var clean string
		var err error
		if pathguard.IsTempPath(runtime.CoreDataDir) {
			clean, err = pathguard.ValidateDirectory(runtime.CoreDataDir)
		} else {
			clean, err = pathguard.RequireChild(store.Dir(), runtime.CoreDataDir)
		}
		if err != nil {
			return nil, fmt.Errorf("manager: invalid core data directory: %w", err)
		}
		runtime.CoreDataDir = clean
	}
	verify, err := adminpass.Open(store.Dir())
	if err != nil {
		return nil, fmt.Errorf("manager: open verification password store: %w", err)
	}
	return &Manager{store: store, current: current, client: client, runtime: runtime, mixedPort: runtime.MixedPort, verify: verify}, nil
}

// AdminPasswordStatus reports whether the strict-mode verification password
// has been configured (never exposes the password itself).
func (m *Manager) AdminPasswordStatus() (bool, error) {
	return m.verify.HasPassword()
}

// SetAdminPassword stores/replaces the strict-mode verification password.
// Replacing requires the current one.
func (m *Manager) SetAdminPassword(password, current string) error {
	return m.verify.Set(password, current)
}

// VerifyAdminPassword checks the strict-mode second factor.
func (m *Manager) VerifyAdminPassword(password string) (bool, error) {
	return m.verify.Verify(password)
}

// BootstrapSite fetches and persists the encrypted remote site configuration.
// The caller must supply the decryption key from a protected local file.
func (m *Manager) BootstrapSite(ctx context.Context, urls []string, configKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	site, err := m.client.FetchRemoteSite(ctx, urls, configKey)
	if err != nil {
		return err
	}
	// 远程配置是兜底来源：它没配版本/下载地址时，保留面板上一次写入的值，
	// 否则一次 RefreshSite 就会把「有新版本」提示清空。
	if site.LatestVersion == "" {
		site.LatestVersion = m.current.Site.LatestVersion
	}
	if site.DownloadURL == "" {
		site.DownloadURL = m.current.Site.DownloadURL
	}
	site.UserAgent = m.client.UserAgent(site)
	m.current.Site = site
	return m.store.Save(m.current)
}

// RefreshSite refreshes the saved remote site settings without accepting new
// untrusted source URLs from LAN clients.
func (m *Manager) RefreshSite(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.current.Site.RemoteConfigURLs) == 0 || m.current.Site.RemoteConfigKey == "" {
		return ErrSiteMissing
	}
	site, err := m.client.FetchRemoteSite(ctx, m.current.Site.RemoteConfigURLs, m.current.Site.RemoteConfigKey)
	if err != nil {
		return err
	}
	if site.LatestVersion == "" {
		site.LatestVersion = m.current.Site.LatestVersion
	}
	if site.DownloadURL == "" {
		site.DownloadURL = m.current.Site.DownloadURL
	}
	site.UserAgent = m.client.UserAgent(site)
	m.current.Site = site
	return m.store.Save(m.current)
}

// Login binds the router to the first successful v2board email. Once bound,
// only the same email can replace credentials or subscription state.
// privateDevice is tri-state (nil = legacy no-expiry login) and the panel
// expiry is returned so the web session can mirror it.
func (m *Manager) Login(ctx context.Context, email, password string, privateDevice *bool) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loginRollback = nil
	email = strings.TrimSpace(email)
	if email == "" || password == "" {
		return 0, errors.New("manager: email and password are required")
	}
	if len(m.current.Site.APISites) == 0 {
		return 0, ErrSiteMissing
	}
	if bound := m.current.Auth.Email; bound != "" && !strings.EqualFold(bound, email) {
		return 0, ErrAccountBound
	}
	dev := v2board.Device{ID: m.current.DeviceID, Info: device.Local()}
	var lastErr error
	// 登录前先探一轮 API 地址，先打实测能通且最快的（探不通的只是垫到最后）。持着 mu 调
	// 没问题：probeAPISites 用的是自己那把 apiProbeMu。
	bases := m.probeAPISites(ctx, append([]string(nil), m.current.Site.APISites...), m.client.UserAgent(m.current.Site), m.current.Site)
	for _, apiBase := range bases {
		site := m.current.Site
		site.APISites = []string{apiBase}
		auth, usedBase, expiresAt, err := m.client.Login(ctx, site, dev, email, password, privateDevice)
		if err != nil {
			lastErr = err
			continue
		}
		candidate := cloneRouterState(m.current)
		previousEmail := candidate.Auth.Email
		previousKey := candidate.Auth.SubscriptionKey
		candidate.Auth = auth
		// 同一账号在复用窗口内重新登录（另一个浏览器、网页会话过期）沿用已抓取的
		// 订阅：不再重复下载，也不会因为重建配置让代理短暂中断。账号不同、订阅密钥
		// 轮换或订阅过旧时清空，由登录后的后台 RefreshSubscription 重新拉取。
		if !strings.EqualFold(previousEmail, email) || previousKey != auth.SubscriptionKey ||
			!candidate.Subscription.Fresh(state.SubscriptionReuseWindow) {
			candidate.Subscription = state.SubscriptionState{}
		}
		candidate.Site = preferAPISite(candidate.Site, usedBase)
		// 保留上次的拦截开关状态：登录/重启不再强制变关（用户要求），
		// 开关状态由 SetProxyEnabled 持久化并在启动时恢复。
		if err := m.store.Save(candidate); err != nil {
			return 0, err
		}
		m.loginRollback = cloneRouterState(m.current)
		m.current = candidate
		return expiresAt, nil
	}
	if lastErr != nil {
		return 0, lastErr
	}
	return 0, ErrSiteMissing
}

// CommitLogin discards the previous state after the caller has successfully
// applied the new subscription and enabled any requested network interception.
func (m *Manager) CommitLogin() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loginRollback = nil
}

// RollbackLogin restores the encrypted state and active core profile that
// preceded the latest successful Login state write.
func (m *Manager) RollbackLogin(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loginRollback == nil {
		return nil
	}
	previous := cloneRouterState(m.loginRollback)
	if err := m.store.Save(previous); err != nil {
		return err
	}
	m.current = previous
	m.loginRollback = nil
	if m.runtime.CoreSocket == "" {
		return nil
	}
	if previous.Runtime.ProxyEnabled && previous.Auth.AuthData != "" && previous.Subscription.Ciphertext != "" {
		return m.applySavedLocked(ctx, "")
	}
	secret, err := m.store.LoadSecret()
	if err != nil {
		return err
	}
	controllerAddr, controllerSecret := m.controllerCredentials()
	return coreclient.Apply(m.runtime.CoreSocket, secret, disabledConfig(controllerAddr, controllerSecret, m.mixedPort))
}

// ApplyInert applies an inert direct profile (with the configured mixed port)
// to a freshly started core so it never binds a conflicting default port
// before a real configuration is applied.
func (m *Manager) ApplyInert(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runtime.CoreSocket == "" {
		return nil
	}
	secret, err := m.store.LoadSecret()
	if err != nil {
		return err
	}
	controllerAddr, controllerSecret := m.controllerCredentials()
	return coreclient.Apply(m.runtime.CoreSocket, secret, disabledConfig(controllerAddr, controllerSecret, m.mixedPort))
}

// RefreshSubscription downloads the next encrypted subscription using the
// saved auth_data. It retains only the response ciphertext and metadata.
// Network downloads happen outside the state mutex so login/status/groups
// requests are never blocked by a slow subscription fetch.
func (m *Manager) RefreshSubscription(ctx context.Context) error {
	m.setSubscriptionRefreshing(true, nil)
	err := m.refreshSubscription(ctx)
	m.setSubscriptionRefreshing(false, err)
	return err
}

func (m *Manager) setSubscriptionRefreshing(refreshing bool, refreshErr error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.subRefreshing = refreshing
	if refreshErr != nil {
		m.subLastErr = subscriptionErrorText(refreshErr)
		// 故障现场：订阅失败的那一刻就把日志抓下来（等定时器就错过现场了）。
		// 开关不在租约内时 diag.Start 那边会跳过，这里只是发个信号。
		diag.Trigger()
	} else {
		m.subLastErr = ""
	}
}

// subscriptionErrorText 把已知失败翻译成给用户看的一句话。subscription_error 会被
// 门户拼成「订阅拉取失败：<这里>」，原先这里是英文 "v2board: session expired"，
// 中文界面上没人看得懂，更不会想到去重新登录；会话失效就该直接说要重新登录。
//
// 2026-10-30 起对齐 FlClash「说人话 + 稳定编号」口径（桌面 commit 21e8fada，
// 编号体系 S01~S04 两端同表）：带编号的失败屏上给用户能照着做、能整条截图
// 发客服的文案；未归类的仍回退原始技术句（原始细节始终在服务端日志里）。
func subscriptionErrorText(err error) string {
	code := subscriptionErrCode(err)
	if code == "" {
		// 归不了类：原句照旧（细节始终在服务端日志里），不硬套一条不准的文案。
		return err.Error()
	}
	// 编号只进日志、**不显示给用户**（2026-11-01 对齐桌面口径）：
	// 客服凭屏上文案前几个字检索，开发凭编号归类；原始错误一并留下便于回溯。
	log.Printf("[notice] code=%s err=%v", code, err)
	return notice.Text(code)
}

// subscriptionErrCode 把已知失败归到 notice 的编号（与桌面 user_err.dart 同表）。
func subscriptionErrCode(err error) notice.Code {
	switch {
	case errors.Is(err, v2board.ErrSessionExpired):
		return notice.AuthExpired
	case errors.Is(err, v2board.ErrSubscribeLinkExpired):
		// 路由端特有自愈路径：下一轮刷新自动续上，无需操作。
		return notice.SubLink
	case errors.Is(err, v2board.ErrInvalidSubscribe):
		// DownloadSubscription 对解密失败始终以 %w 包裹，errors.Is 能穿透。
		return notice.SubDecrypt
	case errors.Is(err, v2board.ErrForceUpdate):
		return notice.ForceUpdate
	}
	if isCertTimeError(err) {
		// 证书「有效期」类错误几乎只可能是设备时钟不对（路由器没有 RTC，
		// 断电后常回到 1970 或固件日期）。必须排在下面的 NoNetwork 之前，
		// 否则 "TLS handshake" 会把用户引到「检查网络」的死路上。
		return notice.ClockSkew
	}
	msg := err.Error()
	if containsAnyFold(msg, "deadline exceeded", "timeout", "超时") {
		return notice.SubTimeout
	}
	if containsAnyFold(msg,
		"connection refused", "no such host", "network is unreachable",
		"connection reset", "broken pipe", "TLS handshake", "dial tcp",
		"connect:", "server misbehaving", "HTTP 502", "HTTP 503", "HTTP 504") {
		return notice.NoNetwork
	}
	return ""
}

// containsAnyFold 大小写不敏感的子串匹配（错误分类用，调用频率低）。
// isCertTimeError 判断错误是否属于「证书有效期」问题（过期 / 尚未生效）。
//
// 只认有效期，不认 UnknownAuthority：后者是设备缺根证书，跟时间无关，
// 混在一起会把「没装 CA」误报成「时间不对」。
func isCertTimeError(err error) bool {
	var invalid x509.CertificateInvalidError
	if errors.As(err, &invalid) {
		return invalid.Reason == x509.Expired
	}
	var verify *tls.CertificateVerificationError
	if errors.As(err, &verify) && verify.Err != nil {
		var inner x509.CertificateInvalidError
		if errors.As(verify.Err, &inner) {
			return inner.Reason == x509.Expired
		}
	}
	// 兜底：老 Go 版本或第三方库只给字符串
	return containsAnyFold(err.Error(),
		"certificate has expired",
		"certificate is not yet valid",
		"certificate validity")
}

func containsAnyFold(msg string, needles ...string) bool {
	lower := strings.ToLower(msg)
	for _, needle := range needles {
		if strings.Contains(lower, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}

// ReportDiagnostics 组装并上报一份诊断包。
//
// 调用方（cmd/lfrouterd 的定时器）负责先判 diag.Active()：开关不在租约内就不该调。
// 这里只做「取当前会话 + 组装 + POST」，失败原样返回，由调用方决定是否重试。
func (m *Manager) ReportDiagnostics(ctx context.Context, header string, lines []string) error {
	m.mu.Lock()
	auth := m.current.Auth
	site := m.current.Site
	m.mu.Unlock()
	if auth.AuthData == "" {
		return ErrNotLoggedIn
	}
	if len(site.APISites) == 0 {
		return ErrSiteMissing
	}
	payload, err := diag.Build(header, lines)
	if err != nil {
		return err
	}
	log.Printf("[diag] 上报诊断包：%d 行，明文 sha=%s…", payload.Lines, payload.SHA[:12])
	return m.client.ReportLog(ctx, site.APISites[0], site, auth, payload.Data, payload.SHA)
}

func (m *Manager) refreshSubscription(ctx context.Context) error {
	m.mu.Lock()
	if m.current.Auth.AuthData == "" || m.current.Auth.Email == "" {
		m.mu.Unlock()
		return ErrNotLoggedIn
	}
	if len(m.current.Site.APISites) == 0 {
		m.mu.Unlock()
		return ErrSiteMissing
	}
	site := m.current.Site
	auth := m.current.Auth
	// 刷订阅同样先测活再打：一个地址最多重试 5 次，撞在打不通的地址上最费时间。
	apiBases := m.probeAPISites(ctx, append([]string(nil), m.current.Site.APISites...), m.client.UserAgent(site), site)
	dev := v2board.Device{ID: m.current.DeviceID, Info: device.Local()}
	m.mu.Unlock()

	var lastErr error
	var fetched state.SubscriptionState
	var fetchedAuth state.AuthState
	var usedBase string
	ok := false
	for _, apiBase := range apiBases {
		candidateSite := site
		candidateSite.APISites = []string{apiBase}
		gotAuth, subscription, err := m.fetchSubscription(ctx, apiBase, candidateSite, auth, dev)
		if err != nil {
			lastErr = err
			// 认证类失败不换站点重试：面板会话已经死了，换下一个 apiBase 只会把同一个
			// 失败再打一遍（登录接口 + 订阅接口各一次 × 站点数）。停下等用户在门户重登。
			if errors.Is(err, v2board.ErrSessionExpired) {
				break
			}
			continue
		}
		fetchedAuth, fetched, usedBase, ok = gotAuth, subscription, apiBase, true
		break
	}
	if !ok {
		if lastErr != nil {
			var forceUpdate *v2board.ForceUpdateError
			if errors.As(lastErr, &forceUpdate) {
				m.mu.Lock()
				m.current.Subscription.ForceUpdate = true
				m.current.Subscription.MinimumVersion = forceUpdate.MinimumVersion
				_ = m.store.Save(m.current)
				m.mu.Unlock()
			}
			return lastErr
		}
		return ErrSiteMissing
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	candidate := cloneRouterState(m.current)
	candidate.Auth = fetchedAuth
	candidate.Subscription = fetched
	candidate.Site = preferAPISite(candidate.Site, usedBase)
	if err := m.store.Save(candidate); err != nil {
		return err
	}
	m.current = candidate
	m.portalOverview = v2board.PortalOverview{}
	m.portalOverviewAt = time.Time{}
	// Re-apply the freshly fetched subscription to the running core so
	// groups/nodes update immediately (no page reload needed).
	if m.runtime.CoreSocket != "" {
		return m.applySavedLocked(ctx, "")
	}
	return nil
}

// DisableProxy keeps the panel session and encrypted subscription but replaces
// the running configuration with an inert direct profile.
func (m *Manager) DisableProxy(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current.Auth.AuthData == "" {
		return ErrNotLoggedIn
	}
	if m.runtime.CoreSocket == "" {
		return errors.New("manager: core socket is not configured")
	}
	secret, err := m.store.LoadSecret()
	if err != nil {
		return err
	}
	controllerAddr := ""
	controllerSecret := ""
	if m.runtime.Controller != nil {
		controllerAddr = m.runtime.Controller.Address
		controllerSecret = m.runtime.Controller.Secret
	}
	if err := coreclient.Apply(m.runtime.CoreSocket, secret, disabledConfig(controllerAddr, controllerSecret, m.mixedPort)); err != nil {
		return err
	}
	m.current.Runtime.ProxyEnabled = false
	return m.store.Save(m.current)
}

// Logout clears every panel and subscription field from encrypted state, then
// replaces the active core configuration with an inert direct profile.
func (m *Manager) Logout(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	candidate := cloneRouterState(m.current)
	if err := m.store.ClearUserState(candidate); err != nil {
		return err
	}
	m.current = candidate
	m.loginRollback = nil
	// 组列表随之作废：登出后内核被换成 inert 直连配置，SubscriptionReady()
	// 必须回 false，否则空配置状态下还能被开启透明代理。
	m.groupOrder = nil
	m.portalOverview = v2board.PortalOverview{}
	m.portalOverviewAt = time.Time{}
	if m.runtime.CoreSocket == "" {
		return m.clearCoreData()
	}
	secret, err := m.store.LoadSecret()
	if err != nil {
		return err
	}
	controllerAddr := ""
	controllerSecret := ""
	if m.runtime.Controller != nil {
		controllerAddr = m.runtime.Controller.Address
		controllerSecret = m.runtime.Controller.Secret
	}
	if err := coreclient.Apply(m.runtime.CoreSocket, secret, disabledConfig(controllerAddr, controllerSecret, m.mixedPort)); err != nil {
		return err
	}
	return m.clearCoreData()
}

func (m *Manager) fetchSubscription(ctx context.Context, apiBase string, site state.SiteState, auth state.AuthState, dev v2board.Device) (state.AuthState, state.SubscriptionState, error) {
	// Keep the presented UA version above the panel gate (getVersion, no auth).
	m.ensureVersion(ctx, apiBase)
	descriptor, err := m.client.GetSubscribe(ctx, apiBase, site, auth, dev)
	if err == nil {
		// 面板账号级诊断开关（2026-11-01 对齐桌面）：随 getSubscribe 下发，
		// 只在内存生效，进程重启回到关闭。
		diag.Apply(descriptor.DiagReport)
	}
	if err != nil {
		return state.AuthState{}, state.SubscriptionState{}, err
	}
	// 健康入口列表 -> 并发测速 -> 选最快 host（明文仅内存；失败回退原 URL）
	if hosts, hostsErr := m.client.GetSubscribeHosts(ctx, apiBase, site, subscribeToken(descriptor.URL), auth.AuthData, m.client.UserAgent(site), descriptor.Key); hostsErr == nil && len(hosts) > 0 {
		log.Printf("[subscribe-hosts] fetched %d hosts", len(hosts)) // 仅计数，无敏感内容
		if best := m.fastestHost(hosts, descriptor.URL, m.client.UserAgent(site)); best != "" {
			log.Printf("[subscribe-hosts] picked fastest: %s", safelog.Redact(best))
			descriptor.URL = best
		}
	} else if hostsErr != nil {
		log.Printf("[subscribe-hosts] failed: %s", safelog.Redact(hostsErr.Error()))
	}
	download, err := m.client.DownloadSubscription(ctx, descriptor, site, dev)
	if err != nil {
		// 面板版本门槛（LFExp 协议 403 + X-LFExp-Min-Version）：抬升 UA 版本后重试一次
		//（一次性订阅 token 已被 403 消费，需重新 GetSubscribe 获取新 URL）。
		var fu *v2board.ForceUpdateError
		if errors.As(err, &fu) && strings.TrimSpace(fu.MinimumVersion) != "" {
			m.client.SetMinimumVersion(fu.MinimumVersion)
			m.mu.Lock()
			m.current.Site.MinimumVersion = v2board.MaxVersion(m.current.Site.MinimumVersion, fu.MinimumVersion)
			_ = m.store.Save(m.current)
			m.mu.Unlock()
			log.Printf("[version] panel gate elevated min to %s; retrying subscription", safelog.Redact(fu.MinimumVersion))
			if descriptor2, e2 := m.client.GetSubscribe(ctx, apiBase, site, auth, dev); e2 == nil {
				if d2, e3 := m.client.DownloadSubscription(ctx, descriptor2, site, dev); e3 == nil {
					descriptor = descriptor2
					download = d2
					err = nil
				} else {
					err = e3
				}
			} else {
				err = e2
			}
		}
		// 普通下载/解密失败：镜像入口可能返回不一致响应（缓存/头透传），
		// 回退到面板返回的原始 subscribe_url（重新 GetSubscribe 获取新的一次性 token）
		if err != nil && !errors.As(err, &fu) {
			log.Printf("[subscribe] mirror download failed: %v; retrying panel origin URL", safelog.Redact(err.Error()))
			if descriptor2, e2 := m.client.GetSubscribe(ctx, apiBase, site, auth, dev); e2 == nil {
				if d2, e3 := m.client.DownloadSubscription(ctx, descriptor2, site, dev); e3 == nil {
					descriptor = descriptor2
					download = d2
					err = nil
				} else {
					err = e3
				}
			} else {
				err = e2
			}
		}
		if err != nil {
			return state.AuthState{}, state.SubscriptionState{}, err
		}
	}
	auth.SubscriptionKey = descriptor.Key
	download.State.ResetDay = descriptor.ResetDay
	download.State.Chatwoot = descriptor.Chatwoot
	return auth, download.State, nil
}

// ensureVersion reads the panel getVersion table (no auth) so the effective
// client version tracks the panel minimum; failures are non-fatal.
func (m *Manager) ensureVersion(ctx context.Context, apiBase string) {
	m.mu.Lock()
	site := m.current.Site
	m.mu.Unlock()
	info, err := m.client.GetVersion(ctx, apiBase, site, m.client.UserAgent(site))
	if err != nil {
		return
	}
	info = info.FilterVersionInfo()
	if info.RouterMinVersion == "" && info.RouterVersion == "" && info.RouterDownloadURL == "" {
		return
	}
	if info.RouterMinVersion != "" {
		m.client.SetMinimumVersion(info.RouterMinVersion)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if info.RouterMinVersion != "" {
		m.current.Site.MinimumVersion = v2board.MaxVersion(m.current.Site.MinimumVersion, info.RouterMinVersion)
	}
	// 最新版本与升级包地址同样要留下：只存最低版本时，路由器只能告诉用户
	// "你必须升级"，却无法回答"有没有新版本"，也无法给出下载地址。
	m.current.Site.LatestVersion = v2board.MaxVersion(m.current.Site.LatestVersion, info.RouterVersion)
	if info.RouterDownloadURL != "" {
		m.current.Site.DownloadURL = info.RouterDownloadURL
	}
	_ = m.store.Save(m.current)
}

// subscribeToken extracts the one-time token from a subscription URL.
func subscribeToken(subscriptionURL string) string {
	parsed, err := url.Parse(subscriptionURL)
	if err != nil {
		return ""
	}
	return parsed.Query().Get("token")
}

// API 地址测活的参数：单个地址 3s、整轮硬上限 4.5s、结果在内存里复用 60s。
// 与 FlClash 两个分支（lib/common/api_hosts.dart / api_host_probe.dart）保持一致。
const (
	apiProbePerBase   = 3 * time.Second
	apiProbeRoundCap  = 4500 * time.Millisecond
	apiProbeTTL       = 60 * time.Second
	apiProbeUserAgent = "LFExp-Probe/1.0"
)

// orderAPISitesByLatency 按测得的延迟决定「先打谁」：通的按延迟升序排前面；没测过的居中；
// 探过但不通的**垫到最后、一个都不删**（万一只剩它可用，还得有个能撞的地方）。不通之间、
// 没测过之间保持原有先后；延迟相同取先出现的。全都不通 = 等于没测，返回原顺序。
func orderAPISitesByLatency(bases []string, latency map[string]int) []string {
	type entry struct {
		base  string
		ms    int // >=0 通的延迟；-1 探过但不通；-2 没测过
		index int
	}
	seen := make(map[string]bool, len(bases))
	entries := make([]entry, 0, len(bases))
	for i, base := range bases {
		if base == "" || seen[base] {
			continue // 列表里重复的地址只留第一次出现的
		}
		seen[base] = true
		ms, ok := latency[base]
		if !ok {
			ms = -2
		}
		entries = append(entries, entry{base: base, ms: ms, index: i})
	}
	rank := func(e entry) int {
		switch {
		case e.ms >= 0:
			return 0
		case e.ms == -2:
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		ri, rj := rank(entries[i]), rank(entries[j])
		if ri != rj {
			return ri < rj
		}
		if ri == 0 && entries[i].ms != entries[j].ms {
			return entries[i].ms < entries[j].ms
		}
		return entries[i].index < entries[j].index
	})
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.base)
	}
	return out
}

// apiProbeFresh 判断缓存能否用于这批地址：必须在 TTL 内，而且地址集合**完全相同**
// （多一个少一个都重测：集合变了说明远程配置换了地址、或登录记住了别的地址）。
// 只是顺序不同算同一批 —— 登录刚把某个地址挪到最前，那正是最该复用测量的时候。
func apiProbeFresh(cachedBases []string, cachedMS map[string]int, cachedAt time.Time, bases []string, now time.Time) bool {
	if cachedMS == nil || cachedAt.IsZero() || len(bases) == 0 {
		return false
	}
	if now.Sub(cachedAt) > apiProbeTTL {
		return false
	}
	seen := make(map[string]bool, len(cachedBases))
	for _, base := range cachedBases {
		seen[base] = true
	}
	if len(bases) != len(seen) {
		return false
	}
	for _, base := range bases {
		if !seen[base] {
			return false
		}
	}
	return true
}

// probeAPISites 在真正轮询 API 地址之前并发探一遍，返回先打谁。三条保证它绝不比今天更慢：
// 整轮有硬上限（超了就作废这轮、按原顺序打，也不记成测量）；结果只在内存里且 60s 内复用；
// 探不通的只是垫到最后不删。调用方：Login 与 refreshSubscription。
//
// 为什么值得做：现网取证里 154.219.117.160 的 18181/18182 是 TCP 连得上、HTTP 永不应答，
// 不测活就要在它上面吃满整个 client 超时才轮到下一个地址 —— 登录转圈十几秒就是这么来的。
// 判据比订阅探活严（要 200 + JSON 的 data 对象），因为前缀配错时 nginx 0.1s 就回 401 HTML，
// 「有响应即通」会把打不通 API 的地址排到最前面。
func (m *Manager) probeAPISites(ctx context.Context, bases []string, ua string, site state.SiteState) []string {
	if len(bases) == 0 {
		return bases
	}
	if ua == "" {
		ua = apiProbeUserAgent
	}
	m.apiProbeMu.Lock()
	cachedBases, cachedMS, cachedAt := m.apiProbeBases, m.apiProbeMS, m.apiProbeAt
	m.apiProbeMu.Unlock()
	if apiProbeFresh(cachedBases, cachedMS, cachedAt, bases, time.Now()) {
		return orderAPISitesByLatency(bases, cachedMS)
	}

	type result struct {
		base string
		ms   int
	}
	results := make(chan result, len(bases))
	roundCtx, cancel := context.WithTimeout(ctx, apiProbeRoundCap)
	defer cancel()
	for _, base := range bases {
		base := base
		go func() {
			// 探活路径同样吃 apiPaths 覆盖（appVersion 键），否则面板换路径后
			// 探活全 404、测速排序退化成原序（功能不坏但白探）。
			probeURL := strings.TrimRight(base, "/") + v2board.PanelPath(site, v2board.APIProbePath)
			results <- result{base: base, ms: m.client.ProbeAPIBase(roundCtx, probeURL, ua, apiProbePerBase)}
		}()
	}
	latency := make(map[string]int, len(bases))
	deadline := time.NewTimer(apiProbeRoundCap)
	defer deadline.Stop()
	got := 0
collect:
	for got < len(bases) {
		select {
		case r := <-results:
			latency[r.base] = r.ms
			got++
		case <-deadline.C:
			break collect
		}
	}
	if got < len(bases) {
		// 整轮超时：这轮作废也不记成测量（免得下一次还以为刚测过），按原顺序打。
		// goroutine 不会滞留：roundCtx 已 cancel，channel 有缓冲，写完就退。
		return bases
	}
	m.apiProbeMu.Lock()
	m.apiProbeBases = append([]string(nil), bases...)
	m.apiProbeMS = latency
	m.apiProbeAt = time.Now()
	m.apiProbeMu.Unlock()
	return orderAPISitesByLatency(bases, latency)
}

// fastestHost probes every base host (plus subscription path/query from the
// reference URL) and returns the fastest full URL; "" means all failed.
func (m *Manager) fastestHost(hosts []string, reference, ua string) string {
	ref, err := url.Parse(reference)
	if err != nil {
		return ""
	}
	pathAndQuery := ref.EscapedPath()
	if ref.RawQuery != "" {
		pathAndQuery += "?" + ref.RawQuery
	}
	type result struct {
		url string
		ms  int
	}
	results := make(chan result, len(hosts))
	for _, host := range hosts {
		host := host
		go func() {
			base := strings.TrimRight(host, "/")
			probeURL := base + pathAndQuery
			ms := m.client.ProbeSubscribeHost(context.Background(), probeURL, ua, 5*time.Second)
			results <- result{url: probeURL, ms: ms}
		}()
	}
	best := ""
	bestMS := -1
	for i := 0; i < len(hosts); i++ {
		r := <-results
		if r.ms < 0 {
			continue
		}
		if best == "" || r.ms < bestMS {
			best, bestMS = r.url, r.ms
		}
	}
	return best
}

func preferAPISite(site state.SiteState, apiBase string) state.SiteState {
	for index, candidate := range site.APISites {
		if candidate != apiBase || index == 0 {
			continue
		}
		site.APISites = append([]string{candidate}, append(site.APISites[:index], site.APISites[index+1:]...)...)
		return site
	}
	return site
}

func cloneRouterState(current *state.RouterState) *state.RouterState {
	candidate := *current
	candidate.Site.RemoteConfigURLs = append([]string{}, current.Site.RemoteConfigURLs...)
	candidate.Site.APISites = append([]string{}, current.Site.APISites...)
	return &candidate
}

// ChatwootConfig returns the widget configuration delivered with the
// subscription (host/website_token) for the server-side support launcher.
func (m *Manager) ChatwootConfig() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current.Subscription.Chatwoot
}

// SetProxyEnabled records the user's interception preference without touching
// the panel session or subscription; applyLocked/DisableProxy enact it.
// Both address families are kept at their current scope (default both on).
func (m *Manager) SetProxyEnabled(ctx context.Context, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current.Runtime.ProxyEnabled = enabled
	m.runtimeProxyOff = false
	if m.current.Runtime.ProxyIPv4 == nil {
		v := true
		m.current.Runtime.ProxyIPv4 = &v
	}
	if m.current.Runtime.ProxyIPv6 == nil {
		v := true
		m.current.Runtime.ProxyIPv6 = &v
	}
	return m.store.Save(m.current)
}

// SetProxyEnabledRuntime updates the in-memory interception preference only
// (no persistence). Used by transient detach/attach flows during core
// restarts so a crash mid-restart never leaves the switch off; the saved
// state keeps governing the next boot.
func (m *Manager) SetProxyEnabledRuntime(enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runtimeProxyOff = !enabled
}

// ProxyScope returns the current IPv4/IPv6 interception flags (default both
// on for legacy state files).
func (m *Manager) ProxyScope() (ipv4, ipv6 bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v4, v6 := true, true
	if m.current.Runtime.ProxyIPv4 != nil {
		v4 = *m.current.Runtime.ProxyIPv4
	}
	if m.current.Runtime.ProxyIPv6 != nil {
		v6 = *m.current.Runtime.ProxyIPv6
	}
	return v4, v6
}

// SetProxyScope persists the per-family interception flags. It does not touch
// ProxyEnabled; applyLocked uses the flags when enabling the firewall.
func (m *Manager) SetProxyScope(ipv4, ipv6 bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v4, v6 := ipv4, ipv6
	m.current.Runtime.ProxyIPv4 = &v4
	m.current.Runtime.ProxyIPv6 = &v6
	return m.store.Save(m.current)
}

// proxyScopeDefault resolves a nil pointer (legacy state) to true (on).
func proxyScopeDefault(v *bool) bool {
	if v == nil {
		return true
	}
	return *v
}

// CommonPortsOnly reports whether the TProxy rules restrict interception to
// well-known ports. It is off by default (also for legacy state): real users
// reach arbitrary ports, so the whitelist is an opt-in restriction and the P2P
// protection lives in the UDP concurrency threshold plus the core's socket cap.
func (m *Manager) CommonPortsOnly() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current.Runtime.CommonPortsOnly == nil {
		return false
	}
	return *m.current.Runtime.CommonPortsOnly
}

// SetCommonPortsOnly persists the port-scope preference. It does not touch
// ProxyEnabled; the firewall is rebuilt by the orchestrator when interception
// is active.
func (m *Manager) SetCommonPortsOnly(enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	value := enabled
	m.current.Runtime.CommonPortsOnly = &value
	return m.store.Save(m.current)
}

// FakeIPRanges returns the fake-ip CIDRs of the last applied core config
// (empty = that family has none).
func (m *Manager) FakeIPRanges() (string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current.Runtime.FakeIPCIDR4, m.current.Runtime.FakeIPCIDR6
}

// ClientPolicy returns the persisted device allow/block lists.
func (m *Manager) ClientPolicy() (allow, block []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.current.Runtime.ClientAllow...), append([]string(nil), m.current.Runtime.ClientBlock...)
}

// SetClientPolicy validates and persists the device allow/block lists. Invalid
// entries are rejected so a typo cannot silently widen access.
func (m *Manager) SetClientPolicy(allow, block []string) error {
	if _, err := firewall.ParseClientPolicy(allow, block); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current.Runtime.ClientAllow = sanitizeClientEntries(allow)
	m.current.Runtime.ClientBlock = sanitizeClientEntries(block)
	return m.store.Save(m.current)
}

// P2PUDPThreshold returns the effective per-device UDP concurrency threshold
// (0 = protection off).
func (m *Manager) P2PUDPThreshold() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current.Runtime.P2PUDPThreshold == nil {
		return firewall.DefaultP2PUDPThreshold
	}
	return *m.current.Runtime.P2PUDPThreshold
}

// SetP2PUDPThreshold persists the threshold: 0 disables the P2P protection, any
// other value must stay within bounds that keep the router usable.
func (m *Manager) SetP2PUDPThreshold(threshold int) error {
	if threshold != 0 && (threshold < 20 || threshold > 3000) {
		return fmt.Errorf("manager: P2P threshold must be 0 or 20-3000, got %d", threshold)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	value := threshold
	m.current.Runtime.P2PUDPThreshold = &value
	return m.store.Save(m.current)
}

// sanitizeClientEntries trims, drops empties and removes duplicates while
// keeping the user's order.
func sanitizeClientEntries(entries []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(entries))
	for _, raw := range entries {
		entry := strings.ToLower(strings.TrimSpace(raw))
		if entry == "" || seen[entry] {
			continue
		}
		seen[entry] = true
		result = append(result, entry)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// Ports returns the locally configured service ports for the dashboard
// status line (mixed / tproxy / dns / controller / web).
func (m *Manager) Ports() map[string]uint16 {
	ports := map[string]uint16{
		"mixed": m.mixedPort,
	}
	if m.mixedPort == 0 {
		ports["mixed"] = 7890 // core default when not overridden
	}
	if m.runtime.Transparent.TProxyPort != 0 {
		ports["tproxy"] = m.runtime.Transparent.TProxyPort
	}
	if m.runtime.Transparent.DNSPort != 0 {
		ports["dns"] = m.runtime.Transparent.DNSPort
	}
	if m.runtime.Controller != nil && m.runtime.Controller.Address != "" {
		if _, portStr, err := net.SplitHostPort(m.runtime.Controller.Address); err == nil {
			if p, err := strconv.ParseUint(portStr, 10, 16); err == nil {
				ports["controller"] = uint16(p)
			}
		}
	}
	return ports
}

// MemoryTuning is the user-adjustable Go heap soft-limit configuration for the
// web (lfrouterd) and core (mihomo) processes. Zero fields mean "keep the
// built-in default" so a value set by install.sh can be cleared from the UI.
type MemoryTuning struct {
	CoreMemLimitMB int `json:"core_mem_limit_mb"`
	CoreGOGC       int `json:"core_gogc"`
	WebMemLimitMB  int `json:"web_mem_limit_mb"`
	WebGOGC        int `json:"web_gogc"`
}

// MemoryTuningBounds defines hard limits enforced before persisting.
const (
	minCoreMemMB = 32
	maxCoreMemMB = 1024
	minWebMemMB  = 16
	maxWebMemMB  = 512
	minGOGC      = 20
	maxGOGC      = 300
)

// MemoryTuning returns the persisted memory tuning (zero = defaults).
func (m *Manager) MemoryTuning() MemoryTuning {
	m.mu.Lock()
	defer m.mu.Unlock()
	rt := m.current.Runtime
	return MemoryTuning{
		CoreMemLimitMB: rt.CoreMemLimitMB,
		CoreGOGC:       rt.CoreGOGC,
		WebMemLimitMB:  rt.WebMemLimitMB,
		WebGOGC:        rt.WebGOGC,
	}
}

// SetMemoryTuning validates and persists user memory settings. Values outside
// the hard bounds are clamped (never rejected) so a typo cannot break the
// router; zero values clear an override back to the built-in default.
func (m *Manager) SetMemoryTuning(t MemoryTuning) (MemoryTuning, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clamp := func(v, lo, hi int) int {
		if v == 0 {
			return 0
		}
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	t.CoreMemLimitMB = clamp(t.CoreMemLimitMB, minCoreMemMB, maxCoreMemMB)
	t.CoreGOGC = clamp(t.CoreGOGC, minGOGC, maxGOGC)
	t.WebMemLimitMB = clamp(t.WebMemLimitMB, minWebMemMB, maxWebMemMB)
	t.WebGOGC = clamp(t.WebGOGC, minGOGC, maxGOGC)
	rt := &m.current.Runtime
	rt.CoreMemLimitMB = t.CoreMemLimitMB
	rt.CoreGOGC = t.CoreGOGC
	rt.WebMemLimitMB = t.WebMemLimitMB
	rt.WebGOGC = t.WebGOGC
	if err := m.store.Save(m.current); err != nil {
		return MemoryTuning{}, err
	}
	return t, nil
}

// Geo modes mirror ShellCrash's compact geo database selection. The core
// downloads the set on next start (geox-url injection), so switching modes
// requires a core restart.
const (
	GeoModeFull = "full" // real GeoLite2/geosite (~13MB total)
	GeoModeLite = "lite" // compact meta-rules-dat lite set (<1MB total)
)

const metaRulesDatBase = "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest"

// geoURLsForMode returns the geox-url field overrides for a mode. Full (or
// empty) returns nil so the core uses its built-in URLs. The lite set is the
// compact meta-rules-dat release used by ShellCrash-style small-storage
// devices (~385KB geoip + ~450KB geosite, well under 1MB total). Lite is the
// default for new installs (empty persisted value resolves to lite).
func geoURLsForMode(mode string) map[string]string {
	if mode == GeoModeLite || mode == "" {
		return map[string]string{
			"geoip":   metaRulesDatBase + "/geoip-lite.dat",
			"mmdb":    metaRulesDatBase + "/geoip-lite.metadb",
			"geosite": metaRulesDatBase + "/geosite-lite.dat",
		}
	}
	return nil
}

// GeoMode returns the persisted geo database mode. Empty persists as lite
// (the small-storage default); only an explicit full choice is stored as
// "full" so users can switch back to the default lite later.
func (m *Manager) GeoMode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	mode := m.current.Runtime.GeoMode
	if mode == "" {
		return GeoModeLite
	}
	return mode
}

// SetGeoMode persists the geo database mode (full|lite). Switching takes
// effect on the next core restart; the web UI exposes a restart button.
func (m *Manager) SetGeoMode(mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != GeoModeFull && mode != GeoModeLite {
		return errors.New("manager: geo mode must be full or lite")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if mode == GeoModeLite {
		// Lite is the built-in default; persist explicitly so the UI rounds
		// trip matches, but treat empty (never set) as lite for old installs.
		m.current.Runtime.GeoMode = mode
	} else {
		m.current.Runtime.GeoMode = GeoModeFull
	}
	return m.store.Save(m.current)
}

// StrictMode reports whether sensitive management endpoints require secondary
// verification (the developer password) on top of the session + CSRF checks.
func (m *Manager) StrictMode() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current.Runtime.StrictMode
}

// SetStrictMode persists the strict-mode preference.
func (m *Manager) SetStrictMode(enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current.Runtime.StrictMode = enabled
	return m.store.Save(m.current)
}

// ApplySaved decrypts the persisted encrypted subscription in memory, selects
// the requested mode, and sends the final YAML over the private core socket.
func (m *Manager) ApplySaved(ctx context.Context, mode string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applySavedLocked(ctx, mode)
}

func (m *Manager) applySavedLocked(ctx context.Context, mode string) error {
	if m.runtime.CoreSocket == "" {
		return errors.New("manager: core socket is not configured")
	}
	if mode != "" {
		mode = strings.ToLower(strings.TrimSpace(mode))
		if mode != configbuilder.ModeSimple && mode != configbuilder.ModeSplit && mode != configbuilder.ModeGlobal {
			return configbuilder.ErrInvalidMode
		}
		m.current.Runtime.OutboundMode = mode
		if err := m.store.Save(m.current); err != nil {
			return err
		}
	}
	plain, err := v2board.DecryptSavedSubscription(m.current.Subscription, m.current.Auth)
	if err != nil {
		return err
	}
	defer zero(plain)
	options := m.runtime.Transparent
	options.DeviceID = m.current.DeviceID
	options.DeviceName = device.Local().Name
	options.OutboundMode = m.current.Runtime.OutboundMode
	options.CertificateDir = m.runtime.CertificateDir
	if m.runtime.Controller != nil {
		options.ControllerAddr = m.runtime.Controller.Address
		options.ControllerSecret = m.runtime.Controller.Secret
	}
	options.GeoURLs = geoURLsForMode(m.current.Runtime.GeoMode)
	options.LocalHosts = m.current.Runtime.LocalHosts
	config, err := configbuilder.Build(plain, options)
	if err != nil {
		return err
	}
	defer zero(config)
	secret, err := m.store.LoadSecret()
	if err != nil {
		return err
	}
	if err := coreclient.Apply(m.runtime.CoreSocket, secret, config); err != nil {
		return err
	}
	m.groupOrder = configbuilder.GroupNames(config)
	// Cache the fake-ip ranges actually in force so the firewall can guard
	// them on the next rule build (the panel may override the default).
	m.current.Runtime.FakeIPCIDR4, m.current.Runtime.FakeIPCIDR6 = configbuilder.FakeIPRanges(config)
	// ProxyEnabled is not forced here: the caller decides whether interception
	// should be active (login keeps it off; SetProxyEnabled(true) turns it on).
	return m.store.Save(m.current)
}

func (m *Manager) controllerCredentials() (string, string) {
	if m.runtime.Controller == nil {
		return "", ""
	}
	return m.runtime.Controller.Address, m.runtime.Controller.Secret
}

// ControllerStatus exposes only the health/version subset of the private
// localhost Controller.
func (m *Manager) ControllerStatus(ctx context.Context) controller.Status {
	m.mu.Lock()
	client := m.runtime.Controller
	m.mu.Unlock()
	if client == nil {
		return controller.Status{}
	}
	return client.Status(ctx)
}

// MemSnapshot 透传内核的内存治理快照（GET /mem，原样 JSON）。
func (m *Manager) MemSnapshot(ctx context.Context) (json.RawMessage, error) {
	m.mu.Lock()
	client := m.runtime.Controller
	m.mu.Unlock()
	if client == nil {
		return nil, errors.New("manager: controller is not configured")
	}
	return client.MemRaw(ctx)
}

// MemPreview 透传「天花板取 ceilingMB 时的预计配额」（GET /mem/preview）。
func (m *Manager) MemPreview(ctx context.Context, ceilingMB int) (json.RawMessage, error) {
	m.mu.Lock()
	client := m.runtime.Controller
	m.mu.Unlock()
	if client == nil {
		return nil, errors.New("manager: controller is not configured")
	}
	return client.MemPreview(ctx, ceilingMB)
}

// SessionShare 读内核当前的 TCP 会话共享额度（limit=0 即一会话一流）。
func (m *Manager) SessionShare(ctx context.Context) (controller.SessionShare, error) {
	m.mu.Lock()
	client := m.runtime.Controller
	m.mu.Unlock()
	if client == nil {
		return controller.SessionShare{}, errors.New("manager: controller is not configured")
	}
	return client.SessionShare(ctx)
}

// SetSessionShareLimit 热调共享额度：只影响之后建立的流，随时可回退，不重启内核。
// 注意内核的 memguard 会在**推导值变化时**（内存压力档位切换）重新下发，所以这是
// 「空闲期的默认值开关」，不是永久锁定。
func (m *Manager) SetSessionShareLimit(ctx context.Context, limit int, upStreams ...int) (controller.SessionShare, error) {
	m.mu.Lock()
	client := m.runtime.Controller
	m.mu.Unlock()
	if client == nil {
		return controller.SessionShare{}, errors.New("manager: controller is not configured")
	}
	return client.SetSessionShareLimit(ctx, limit, upStreams...)
}

// Groups lists policy groups through the private localhost Controller, ordered
// to match the panel subscription config (mihomo returns an unordered map).
func (m *Manager) Groups(ctx context.Context) ([]controller.Group, error) {
	m.mu.Lock()
	client := m.runtime.Controller
	order := append([]string(nil), m.groupOrder...)
	m.mu.Unlock()
	if client == nil {
		return nil, errors.New("manager: controller is not configured")
	}
	groups, err := client.Groups(ctx)
	if err != nil {
		return nil, err
	}
	if len(order) == 0 {
		return groups, nil
	}
	index := make(map[string]int, len(order))
	for i, name := range order {
		index[name] = i
	}
	sort.SliceStable(groups, func(i, j int) bool {
		ii, iok := index[groups[i].Name]
		jj, jok := index[groups[j].Name]
		if iok && jok {
			return ii < jj
		}
		if iok {
			return true
		}
		if jok {
			return false
		}
		return groups[i].Name < groups[j].Name
	})
	return groups, nil
}

// SetProxy changes a selector child without exposing Controller credentials.
//
// When "close stale connections on switch" is enabled (the default) the group's
// already-established connections are closed right after the switch, so the new
// node carries the traffic immediately. Only that one group is affected; the
// core matches connections by policy-group chain, so other groups and direct
// traffic keep running.
func (m *Manager) SetProxy(ctx context.Context, group, proxy string) error {
	group, groupOK := controller.SanitizeName(group)
	proxy, proxyOK := controller.SanitizeName(proxy)
	if !groupOK || !proxyOK {
		return errors.New("manager: invalid proxy selection")
	}
	m.mu.Lock()
	client := m.runtime.Controller
	closeStale := proxyScopeDefault(m.current.Runtime.CloseStaleOnSwitch)
	m.mu.Unlock()
	if client == nil {
		return errors.New("manager: controller is not configured")
	}
	if err := client.SetProxy(ctx, group, proxy); err != nil {
		return err
	}
	if closeStale {
		// The switch itself already succeeded, so a failure here is reported
		// but never turns into an error for the caller.
		closed, err := client.CloseConnectionsByGroup(ctx, group)
		if err != nil {
			fmt.Fprintf(os.Stderr, "close_stale_connections_failed: group=%s err=%v\n", group, err)
		} else if closed > 0 {
			fmt.Fprintf(os.Stderr, "close_stale_connections: group=%s closed=%d\n", group, closed)
		}
	}
	return nil
}

// CloseStaleOnSwitch reports whether switching a node also closes that group's
// established connections (default on for legacy state files).
func (m *Manager) CloseStaleOnSwitch() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return proxyScopeDefault(m.current.Runtime.CloseStaleOnSwitch)
}

// SetCloseStaleOnSwitch persists the preference. It takes effect on the next
// node switch; no core restart is involved.
func (m *Manager) SetCloseStaleOnSwitch(enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	value := enabled
	m.current.Runtime.CloseStaleOnSwitch = &value
	return m.store.Save(m.current)
}

// Delay runs a bounded Controller health check for an existing group or node.
func (m *Manager) Delay(ctx context.Context, name string) (uint16, error) {
	name, ok := controller.SanitizeName(name)
	if !ok {
		return 0, errors.New("manager: invalid proxy name")
	}
	m.mu.Lock()
	client := m.runtime.Controller
	m.mu.Unlock()
	if client == nil {
		return 0, errors.New("manager: controller is not configured")
	}
	// Apple's captive-portal health endpoint (plain HTTP, no TLS handshake
	// overhead) answers 200, so the expected_status below must match it.
	return client.Delay(ctx, name, "http://captive.apple.com/generate_204", 5*time.Second)
}

// PortalTelegram returns only the Telegram bot/group config needed by the
// join-group dialog, fetched live from the panel on demand.
func (m *Manager) PortalTelegram(ctx context.Context) (map[string]any, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return nil, err
	}
	return m.client.PortalTelegram(ctx, site, auth)
}

// PortalOverview returns the browser-safe user-center snapshot using copied
// credentials so panel network requests do not hold the state mutex. A fresh
// snapshot (≤30s) is served from cache: one overview fans out a dozen panel
// requests, which is noticeable on low-memory routers.
func (m *Manager) PortalOverview(ctx context.Context) (v2board.PortalOverview, error) {
	m.mu.Lock()
	if m.current.Auth.AuthData != "" && time.Since(m.portalOverviewAt) < portalOverviewTTL {
		cached := m.portalOverview
		m.mu.Unlock()
		return cached, nil
	}
	m.mu.Unlock()
	site, auth, err := m.portalCredentials()
	if err != nil {
		return v2board.PortalOverview{}, err
	}
	overview, err := m.client.PortalOverview(ctx, site, auth)
	if err != nil {
		return v2board.PortalOverview{}, err
	}
	// Chatwoot widget config comes from getSubscribe; attach it for the
	// in-browser support launcher (with the signed-in user identity). The
	// read must stay inside the mutex: m.current is swapped by concurrent
	// Login/RefreshSubscription calls.
	m.mu.Lock()
	if overview.Chatwoot == nil {
		overview.Chatwoot = m.current.Subscription.Chatwoot
	}
	// Live subscription JSON (plan/traffic/allow_new_period) powers the
	// user-center renew / traffic-reset buttons, same as the Flutter client.
	m.mu.Unlock()
	if data, subErr := m.client.PortalSubscription(ctx, site, auth); subErr == nil {
		overview.Subscription = data
	} else {
		overview.Unavailable = append(overview.Unavailable, "subscription")
	}
	m.mu.Lock()
	m.portalOverview = overview
	m.portalOverviewAt = time.Now()
	m.mu.Unlock()
	return overview, nil
}

// invalidatePortalOverview 丢弃用户中心缓存（登出/订阅刷新后调用）。
func (m *Manager) invalidatePortalOverview() {
	m.mu.Lock()
	m.portalOverview = v2board.PortalOverview{}
	m.portalOverviewAt = time.Time{}
	m.mu.Unlock()
}

// PortalShop returns only the sections the shop view needs, so the plan store
// renders quickly without waiting for the whole user center.
func (m *Manager) PortalShop(ctx context.Context) (v2board.PortalOverview, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return v2board.PortalOverview{}, err
	}
	return m.client.PortalShop(ctx, site, auth)
}

// PortalPlans returns only the plan list (FlClash SiteApi.plans equivalent).
func (m *Manager) PortalPlans(ctx context.Context) ([]map[string]any, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return nil, err
	}
	return m.client.PortalPlans(ctx, site, auth)
}

// PortalUserBrief returns user info + live subscription (FlClash
// UserCenterView._load equivalent), keeping the user center fast.
func (m *Manager) PortalUserBrief(ctx context.Context) (v2board.PortalOverview, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return v2board.PortalOverview{}, err
	}
	return m.client.PortalUserBrief(ctx, site, auth)
}

// UploadTicketImage uploads a ticket image through the panel and returns its URL.
func (m *Manager) UploadTicketImage(ctx context.Context, filename string, content []byte) (string, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return "", err
	}
	return m.client.UploadTicketImage(ctx, site, auth, filename, content)
}

// PortalAction executes one fixed, validated panel mutation. Browser callers
// cannot provide an upstream path, method, API base, or authorization value.
func (m *Manager) PortalAction(ctx context.Context, action v2board.PortalAction) (any, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return nil, err
	}
	removeCurrent := false
	if action.Type == v2board.ActionRemoveSession {
		removeCurrent, err = m.client.PortalSessionIsCurrent(ctx, site, auth, action.SessionID)
		if err != nil {
			return nil, err
		}
	}
	result, err := m.client.PortalAction(ctx, site, auth, action)
	if err != nil {
		return nil, err
	}
	switch action.Type {
	case v2board.ActionChangeEmail:
		if err := m.updateBoundEmail(action.NewEmail); err != nil {
			return nil, err
		}
	case v2board.ActionChangePassword, v2board.ActionResetSecurity:
		// Re-login keeps the same private/device flag so the session TTL is not
		// silently downgraded after a password change.
		priv := m.current.Auth.PrivateDevice
		if _, err := m.Login(ctx, auth.Email, action.NewPassword, &priv); err != nil {
			logoutErr := m.Logout(ctx)
			if logoutErr != nil {
				return nil, fmt.Errorf("%w: re-login failed: %v; local cleanup failed: %v", ErrLocalLogoutRequired, err, logoutErr)
			}
			return nil, fmt.Errorf("%w: re-login failed: %v", ErrLocalLogoutRequired, err)
		}
		return v2board.PortalActionOutcome{Value: true, BrowserLogout: true, Reapply: true}, nil
	case v2board.ActionClearSessions, v2board.ActionDeleteAccount:
		return v2board.PortalActionOutcome{Value: true, LocalLogout: true}, nil
	case v2board.ActionRemoveSession:
		return v2board.PortalActionOutcome{Value: result, LocalLogout: removeCurrent}, nil
	}
	return v2board.PortalActionOutcome{Value: result}, nil
}

// PortalTicket returns a browser-safe detail view for one owned ticket.
func (m *Manager) PortalTicket(ctx context.Context, ticketID int) (v2board.TicketDetail, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return v2board.TicketDetail{}, err
	}
	return m.client.PortalTicket(ctx, site, auth, ticketID)
}

func (m *Manager) updateBoundEmail(email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	candidate := cloneRouterState(m.current)
	candidate.Auth.Email = strings.TrimSpace(email)
	if err := m.store.Save(candidate); err != nil {
		return err
	}
	m.current = candidate
	return nil
}

// PortalOrderStatus checks a single order through the fixed status endpoint.
func (m *Manager) PortalOrderStatus(ctx context.Context, tradeNo string) (v2board.OrderStatus, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return v2board.OrderStatus{}, err
	}
	return m.client.PortalOrderStatus(ctx, site, auth, tradeNo)
}

func (m *Manager) portalCredentials() (state.SiteState, state.AuthState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current.Auth.AuthData == "" || m.current.Auth.Email == "" {
		return state.SiteState{}, state.AuthState{}, ErrNotLoggedIn
	}
	if len(m.current.Site.APISites) == 0 {
		return state.SiteState{}, state.AuthState{}, ErrSiteMissing
	}
	site := m.current.Site
	site.APISites = append([]string{}, m.current.Site.APISites...)
	site.RemoteConfigURLs = append([]string{}, m.current.Site.RemoteConfigURLs...)
	return site, m.current.Auth, nil
}

// PortalSubscription returns the signed-in account's live subscription info
// (plan / traffic / allow_new_period) refreshed straight from the panel.
func (m *Manager) PortalSubscription(ctx context.Context) (map[string]any, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return nil, err
	}
	return m.client.PortalSubscription(ctx, site, auth)
}

// SubscriptionReady 报告当前内存里是否有一份「能拿来代理」的订阅配置：
// 以最近一次成功注入内核的配置里是否有策略组为准（configbuilder.GroupNames）。
// 空订阅 / 订阅从未拉到 / 登出后未重新登录时为 false——开启透明代理前必须
// 先有可用节点，否则空配置接管全屋流量（对齐 FlClash「订阅未就绪禁止开 VPN」
// 防呆，桌面 commit 851e7e24）。会话失效但旧订阅还在内核里跑时仍为 true。
func (m *Manager) SubscriptionReady() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.groupOrder) > 0
}

// Snapshot returns no cryptographic, account-session, or subscription-content
// secret, so it is safe for an authenticated LAN management page.
func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	upload, download, total, expire := parseSubscriptionUserInfo(m.current.Subscription.UserInfo)
	return Snapshot{
		BoundEmail:             m.current.Auth.Email,
		ResetDay:               m.current.Subscription.ResetDay,
		SiteReady:              len(m.current.Site.APISites) != 0,
		SiteName:               m.current.Site.SiteName,
		SiteNameZh:             m.current.Site.SiteNameZh,
		SiteLogo:               m.current.Site.Logo,
		LoggedIn:               m.current.Auth.AuthData != "",
		ProxyEnabled:           m.current.Runtime.ProxyEnabled && !m.runtimeProxyOff,
		ProxyIPv4:              proxyScopeDefault(m.current.Runtime.ProxyIPv4),
		ProxyIPv6:              proxyScopeDefault(m.current.Runtime.ProxyIPv6),
		OutboundMode:           m.current.Runtime.OutboundMode,
		SubscriptionAt:         m.current.Subscription.FetchedAt,
		SubscriptionRefreshing: m.subRefreshing,
		SubscriptionError:      m.subLastErr,
		UserInfo:               m.current.Subscription.UserInfo,
		ForceUpdate:            m.current.Subscription.ForceUpdate,
		MinimumVersion:         m.current.Subscription.MinimumVersion,
		LatestVersion:          m.current.Site.LatestVersion,
		UpdateAvailable:        v2board.Newer(m.current.Site.LatestVersion, strings.TrimSpace(m.client.Version)),
		UpdateURL:              m.current.Site.DownloadURL,
		ProductVersion:         strings.TrimSpace(m.client.Version), Upload: upload,
		Download:              download,
		Total:                 total,
		Expire:                expire,
		MinLatencyThresholdMs: m.current.Site.MinLatencyMs,
		LatencyReductionPct:   m.current.Site.LatencyReducePct,
	}
}

func parseSubscriptionUserInfo(value string) (int64, int64, int64, int64) {
	var upload, download, total, expire int64
	for _, part := range strings.Split(value, ";") {
		key, raw, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil {
			continue
		}
		switch key {
		case "upload":
			upload = parsed
		case "download":
			download = parsed
		case "total":
			total = parsed
		case "expire":
			expire = parsed
		}
	}
	return upload, download, total, expire
}

func disabledConfig(controllerAddr, controllerSecret string, mixedPort uint16) []byte {
	config := "mode: direct\nallow-lan: false\nbind-address: 127.0.0.1\nport: 0\nsocks-port: 0\nredir-port: 0\ntproxy-port: 0\nmixed-port: " + fmt.Sprintf("%d", mixedPort) + "\ndns:\n  enable: false\n"
	if controllerAddr != "" && controllerSecret != "" {
		config += "external-controller: " + controllerAddr + "\nsecret: " + controllerSecret + "\n"
	}
	return []byte(config)
}

func (m *Manager) clearCoreData() error {
	dir := strings.TrimSpace(m.runtime.CoreDataDir)
	if dir == "" {
		return nil
	}
	var clean string
	var err error
	if pathguard.IsTempPath(dir) {
		clean, err = pathguard.ValidateDirectory(dir)
	} else {
		clean, err = pathguard.RequireChild(m.store.Dir(), dir)
	}
	if err != nil {
		return fmt.Errorf("manager: invalid core data directory: %w", err)
	}
	if err := os.MkdirAll(clean, 0o700); err != nil {
		return fmt.Errorf("manager: recreate core runtime data: %w", err)
	}
	return clearCoreDataKeepGeodata(clean)
}

// keepCoreDataEntry 保留与账号/配置无关、但重新下载代价很高的内核数据：
// GeoIP 库与规则缓存。登出时清空它们会让内核下次启动去 GitHub 重新下载，
// 国内网络下超时即报 invalid configuration，连带把代理开关关掉。
func keepCoreDataEntry(name string) bool {
	switch strings.ToLower(name) {
	case "rules", "geoip.metadb", "geoip.dat", "geosite.dat", "geosite.db", "geosite.metadb":
		return true
	}
	return false
}

// clearCoreDataKeepGeodata 删除目录内除 GeoIP/规则缓存以外的内容。
func clearCoreDataKeepGeodata(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if keepCoreDataEntry(entry.Name()) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return os.Chmod(dir, 0o700)
}

func zero(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

// RequireBoundAccount returns a stable external error for LAN clients without
// exposing the internally saved account identity.
func RequireBoundAccount(err error) error {
	if errors.Is(err, ErrAccountBound) {
		return ErrAccountBound
	}
	return fmt.Errorf("manager operation failed: %w", err)
}
