package manager

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"router-lfexp/internal/mmfile"
	"router-lfexp/internal/pathguard"
	"router-lfexp/internal/state"
	"router-lfexp/internal/v2board"
)

// QuickLogin returns a one-time website login URL (EZ user center auto
// sign-in) for the currently signed-in router account. redirect is fixed to
// dashboard, matching FlClash SiteApi.quickLoginUrl.
func (m *Manager) QuickLogin(ctx context.Context) (string, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return "", err
	}
	return m.client.QuickLogin(ctx, site, auth, "dashboard")
}

// guestConfigCacheTTL：站点配置缓存有效期。站点在外网（真机实测单次 0.9–25s，
// 路由出网抖动大），而登录页每次打开都会请求它——有缓存就不再每访一次远程，
// 远端取不到时也能用上一份顶着。
const guestConfigCacheTTL = 10 * time.Minute

type guestConfigCacheFile struct {
	FetchedAt int64                `json:"fetched_at"`
	Config    *v2board.GuestConfig `json:"config"`
}

func (m *Manager) guestConfigCachePath() string {
	return filepath.Join(m.store.Dir(), "guest-config.json")
}

func (m *Manager) readGuestConfigCache() *guestConfigCacheFile {
	raw, err := os.ReadFile(m.guestConfigCachePath())
	if err != nil {
		return nil
	}
	var cached guestConfigCacheFile
	if err := json.Unmarshal(raw, &cached); err != nil || cached.Config == nil {
		return nil
	}
	return &cached
}

func (m *Manager) writeGuestConfigCache(config *v2board.GuestConfig) {
	if config == nil {
		return
	}
	raw, err := json.Marshal(guestConfigCacheFile{FetchedAt: time.Now().Unix(), Config: config})
	if err != nil {
		return
	}
	_ = os.WriteFile(m.guestConfigCachePath(), raw, 0o600)
}

// GuestConfig returns the public site configuration used by the login page.
// 远端优先、本地兜底：10 分钟内的缓存直接返回；取远端失败时回退上一份
// 缓存（无论多旧），避免登录页因远程抖动显示「无法读取站点配置」。
func (m *Manager) GuestConfig(ctx context.Context) (*v2board.GuestConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.current.Site.APISites) == 0 {
		return nil, ErrSiteMissing
	}
	cached := m.readGuestConfigCache()
	if cached != nil && time.Since(time.Unix(cached.FetchedAt, 0)) < guestConfigCacheTTL {
		return cached.Config, nil
	}
	site := m.current.Site
	site.APISites = append([]string{}, m.current.Site.APISites...)
	config, err := m.client.GuestConfig(ctx, site)
	if err != nil {
		if cached != nil {
			return cached.Config, nil
		}
		return nil, err
	}
	m.writeGuestConfigCache(config)
	return config, nil
}

// Register creates a new panel account through the configured API sites.
func (m *Manager) Register(ctx context.Context, email, password, inviteCode, emailCode string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.current.Site.APISites) == 0 {
		return ErrSiteMissing
	}
	site := m.current.Site
	site.APISites = append([]string{}, m.current.Site.APISites...)
	return m.client.Register(ctx, site, strings.TrimSpace(email), password, inviteCode, emailCode)
}

// Forget resets the panel account password after email-verification.
func (m *Manager) Forget(ctx context.Context, email, password, emailCode string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.current.Site.APISites) == 0 {
		return ErrSiteMissing
	}
	site := m.current.Site
	site.APISites = append([]string{}, m.current.Site.APISites...)
	return m.client.Forget(ctx, site, strings.TrimSpace(email), password, emailCode)
}

// SendEmailVerify sends a one-time verification code. isForget selects the
// panel branch (register vs. password reset).
func (m *Manager) SendEmailVerify(ctx context.Context, email string, isForget bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.current.Site.APISites) == 0 {
		return ErrSiteMissing
	}
	site := m.current.Site
	site.APISites = append([]string{}, m.current.Site.APISites...)
	return m.client.SendEmailVerify(ctx, site, strings.TrimSpace(email), isForget)
}

// OAuthURL requests the provider authorization URL. redirect is the router
// local callback path that the panel will send the browser back to.
func (m *Manager) OAuthURL(ctx context.Context, kind, redirect string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.current.Site.APISites) == 0 {
		return "", ErrSiteMissing
	}
	site := m.current.Site
	site.APISites = append([]string{}, m.current.Site.APISites...)
	return m.client.OAuthAuth(ctx, site, kind, redirect)
}

// OAuthComplete accepts an external auth_data from the OAuth callback,
// validates it against the panel, and binds it as the current router session.
// It returns the account email.
func (m *Manager) OAuthComplete(ctx context.Context, authData string) (string, error) {
	if strings.TrimSpace(authData) == "" {
		return "", errors.New("manager: OAuth auth_data is empty")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.current.Site.APISites) == 0 {
		return "", ErrSiteMissing
	}
	site := m.current.Site
	site.APISites = append([]string{}, m.current.Site.APISites...)
	email, err := m.client.LoginWithAuthData(ctx, site, authData)
	if err != nil {
		return "", err
	}
	candidate := cloneRouterState(m.current)
	candidate.Auth = state.AuthState{
		Email:           email,
		AuthData:        authData,
		AuthenticatedAt: time.Now().UTC().Unix(),
	}
	if err := m.store.Save(candidate); err != nil {
		return "", err
	}
	m.current = candidate
	return email, nil
}

// Servers returns the sanitized server list with unlock results.
func (m *Manager) Servers(ctx context.Context) ([]v2board.ServerUnlock, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return nil, err
	}
	return m.client.Servers(ctx, site, auth)
}

// PortalSection fetches one sanitized portal section for lightweight refreshes.
func (m *Manager) PortalSection(ctx context.Context, name string) (any, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return nil, err
	}
	return m.client.PortalSection(ctx, site, auth, name)
}

// Invite returns the sanitized invite overview for the signed-in account.
func (m *Manager) Invite(ctx context.Context) (map[string]any, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return nil, err
	}
	return m.client.InviteFetch(ctx, site, auth)
}

// InviteDetails returns the sanitized invitation registration records.
func (m *Manager) InviteDetails(ctx context.Context) ([]v2board.InviteDetail, error) {
	site, auth, err := m.portalCredentials()
	if err != nil {
		return nil, err
	}
	return m.client.InviteDetails(ctx, site, auth)
}

// PortalSiteRoot returns the public site root (for open-in-new-tab links
// such as docs and the customer service widget).
func (m *Manager) PortalSiteRoot(ctx context.Context) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.current.Site.APISites) == 0 {
		return ""
	}
	return v2board.SiteRoot(m.current.Site.APISites[0])
}

// BrandLogo reads the locally cached brand logo (packaged asset or previously
// downloaded remote logo). The path is never exposed to the browser. The file
// is memory-mapped so the logo does not hold a resident heap copy.
func (m *Manager) BrandLogo() ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	logoPath := strings.TrimSpace(m.current.Site.Logo)
	if logoPath == "" {
		return nil, nil
	}
	// Only local files are served; remote URLs are handled by the caller.
	if strings.HasPrefix(logoPath, "http://") || strings.HasPrefix(logoPath, "https://") {
		return nil, nil
	}
	clean, err := pathguard.RequireChild(m.store.Dir(), logoPath)
	if err != nil {
		return nil, nil
	}
	view, err := mmfile.Open(clean)
	if err != nil {
		return nil, err
	}
	defer func() { _ = view.Close() }()
	return append([]byte(nil), view.Bytes()...), nil
}
