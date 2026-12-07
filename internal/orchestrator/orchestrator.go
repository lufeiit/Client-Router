// Package orchestrator joins subscription refresh, in-memory core apply, and
// optional transparent-proxy firewall activation into one ordered operation.
package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"

	"router-lfexp/internal/controller"
	"router-lfexp/internal/devmode"
	"router-lfexp/internal/firewall"
	"router-lfexp/internal/manager"
	"router-lfexp/internal/telemetry"
	"router-lfexp/internal/v2board"
)

// Network is activated only after Manager.ApplySaved has completed.
type Network interface {
	Enable(ipv4, ipv6 bool) error
	Disable() error
	// SetCommonPorts/SetFakeIPRanges update the port whitelist and the fake-ip
	// guard used by the next start, reporting whether a value changed so the
	// caller knows the installed rules are stale.
	SetCommonPorts(ports string) bool
	SetFakeIPRanges(ipv4, ipv6 string) bool
	// SetClientPolicy installs the device allow/block policy (IP and MAC
	// entries) used by the next start.
	SetClientPolicy(policy firewall.ClientPolicy) bool
	// SetP2PUDPThreshold installs the per-device UDP concurrency threshold.
	SetP2PUDPThreshold(threshold int) bool
}

// Controller implements the LAN Web backend without leaking the core or state
// store details to HTTP handlers.
type Controller struct {
	mu        sync.Mutex
	manager   *manager.Manager
	network   Network
	telemetry *telemetry.Collector
	dev       *devmode.Lock
	refreshed map[string]struct{}
	// p2p 监视单设备 UDP 并发，把超阈值的设备写进防火墙的旁路集合。
	p2p *firewall.P2PGuard
	// restarter, when set, restarts the supervised core process (wired by
	// lfrouterd). It is used by the web UI to apply memory tuning that only
	// takes effect on a fresh process.
	restarter func(context.Context) error
}

// New returns a control surface for a running local core.
func New(manager *manager.Manager, network Network) *Controller {
	// Normalize typed nil (e.g. a nil *firewall.Controller stored in an
	// interface) so later nil checks do not panic on method calls.
	if network != nil {
		value := reflect.ValueOf(network)
		if (value.Kind() == reflect.Ptr || value.Kind() == reflect.Interface) && value.IsNil() {
			network = nil
		}
	}
	return &Controller{manager: manager, network: network, refreshed: map[string]struct{}{}}
}

// StartP2PGuard 启动「单设备 UDP 并发超阈值就旁路」的后台采样。
//
// 阈值与是否运行都从 manager 实时读取，所以界面上改阈值立即生效。nft 里写不了
// 这个判定（见 firewall/p2pguard.go 的说明），因此放在用户态。
func (c *Controller) StartP2PGuard() {
	c.mu.Lock()
	if c.p2p == nil {
		c.p2p = firewall.NewP2PGuard(
			func() int { return c.manager.P2PUDPThreshold() },
			func() bool { return c.manager.Snapshot().ProxyEnabled },
		)
	}
	guard := c.p2p
	c.mu.Unlock()
	guard.Start()
}

// SetDevMode attaches the developer-mode password lock (state dir based).
func (c *Controller) SetDevMode(lock *devmode.Lock) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dev = lock
}

// AttachTelemetry connects a private localhost Controller sampler after the
// core has started. Samples remain in memory only.
func (c *Controller) AttachTelemetry(collector *telemetry.Collector) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.telemetry = collector
}

// Telemetry returns a browser-safe snapshot of private core data.
func (c *Controller) Telemetry() telemetry.Snapshot {
	c.mu.Lock()
	collector := c.telemetry
	c.mu.Unlock()
	if collector == nil {
		return telemetry.Snapshot{}
	}
	return collector.Snapshot()
}

func (c *Controller) Snapshot() manager.Snapshot { return c.manager.Snapshot() }

// MemoryTuning returns the persisted Go heap soft-limit configuration.
func (c *Controller) MemoryTuning() manager.MemoryTuning {
	return c.manager.MemoryTuning()
}

// SetMemoryTuning validates, persists, and applies the user memory settings.
// The web process is re-tuned in place; the core process picks the new values
// up on its next restart (documented in the UI).
func (c *Controller) SetMemoryTuning(t manager.MemoryTuning) (manager.MemoryTuning, error) {
	return c.manager.SetMemoryTuning(t)
}

// GeoMode returns the persisted geo database mode (full|lite).
func (c *Controller) GeoMode() string {
	return c.manager.GeoMode()
}

// SetGeoMode persists the geo database mode. Takes effect on core restart.
func (c *Controller) SetGeoMode(mode string) error {
	return c.manager.SetGeoMode(mode)
}

// StrictMode reports whether sensitive endpoints require secondary verification.
func (c *Controller) StrictMode() bool {
	return c.manager.StrictMode()
}

// SetStrictMode persists the strict-mode preference.
func (c *Controller) SetStrictMode(enabled bool) error {
	return c.manager.SetStrictMode(enabled)
}

// AdminPasswordStatus reports whether the strict-mode verification password is set.
func (c *Controller) AdminPasswordStatus() (bool, error) {
	return c.manager.AdminPasswordStatus()
}

// SetAdminPassword stores/replaces the strict-mode verification password.
func (c *Controller) SetAdminPassword(password, current string) error {
	return c.manager.SetAdminPassword(password, current)
}

// VerifyAdminPassword checks the strict-mode second factor.
func (c *Controller) VerifyAdminPassword(password string) (bool, error) {
	return c.manager.VerifyAdminPassword(password)
}

// SetCoreRestarter wires the supervisor restart hook so the web UI can apply
// memory tuning that requires a fresh core process.
func (c *Controller) SetCoreRestarter(restarter func(context.Context) error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.restarter = restarter
}

// RestartCore restarts the supervised core process (stop + start + re-apply
// subscription), picking up persisted memory tuning. It is a no-op error when
// no restarter is wired (e.g. non-supervised modes).
func (c *Controller) RestartCore(ctx context.Context) error {
	c.mu.Lock()
	restarter := c.restarter
	c.mu.Unlock()
	if restarter == nil {
		return errors.New("orchestrator: core restart is unavailable")
	}
	return restarter(ctx)
}

func (c *Controller) ControllerStatus(ctx context.Context) controller.Status {
	return c.manager.ControllerStatus(ctx)
}

// MemSnapshot 内核内存治理快照（内存预算 → 各层配额 → 闸门拒绝计数）。
func (c *Controller) MemSnapshot(ctx context.Context) (json.RawMessage, error) {
	return c.manager.MemSnapshot(ctx)
}

// MemPreview 「天花板取 ceilingMB 时的预计配额」，供 Web 做联动预览。
func (c *Controller) MemPreview(ctx context.Context, ceilingMB int) (json.RawMessage, error) {
	return c.manager.MemPreview(ctx, ceilingMB)
}

// SessionShare / SetSessionShareLimit 暴露「TCP 会话共享（一会话多流）」
// 的当前额度与热调入口给局域网 UI。limit=0 即关闭（回到一会话一流）。
func (c *Controller) SessionShare(ctx context.Context) (controller.SessionShare, error) {
	return c.manager.SessionShare(ctx)
}

func (c *Controller) SetSessionShareLimit(ctx context.Context, limit int, upStreams ...int) (controller.SessionShare, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.manager.SetSessionShareLimit(ctx, limit, upStreams...)
}

func (c *Controller) Groups(ctx context.Context) ([]controller.Group, error) {
	return c.manager.Groups(ctx)
}

func (c *Controller) ChatwootConfig() map[string]any {
	return c.manager.ChatwootConfig()
}

func (c *Controller) SetProxy(ctx context.Context, group, proxy string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.manager.SetProxy(ctx, group, proxy)
}

// CloseStaleOnSwitch / SetCloseStaleOnSwitch expose the "close the group's old
// connections when its node is switched" preference to the LAN UI.
func (c *Controller) CloseStaleOnSwitch() bool {
	return c.manager.CloseStaleOnSwitch()
}

func (c *Controller) SetCloseStaleOnSwitch(enabled bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.manager.SetCloseStaleOnSwitch(enabled)
}

// LocalHosts / SetLocalHosts expose the "domain → LAN address" overrides to the
// LAN UI. Applying them re-sends the core config, so the lock serializes it
// with the other state-changing operations.
func (c *Controller) LocalHosts() map[string]string {
	return c.manager.LocalHosts()
}

func (c *Controller) SetLocalHosts(ctx context.Context, hosts map[string]string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.manager.SetLocalHosts(ctx, hosts)
}

func (c *Controller) Delay(ctx context.Context, name string) (uint16, error) {
	return c.manager.Delay(ctx, name)
}

func (c *Controller) PortalOverview(ctx context.Context) (v2board.PortalOverview, error) {
	return c.manager.PortalOverview(ctx)
}

func (c *Controller) PortalSubscription(ctx context.Context) (map[string]any, error) {
	return c.manager.PortalSubscription(ctx)
}

func (c *Controller) PortalAction(ctx context.Context, action v2board.PortalAction) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	wasEnabled := c.manager.Snapshot().ProxyEnabled
	result, err := c.manager.PortalAction(ctx, action)
	if err != nil {
		if errors.Is(err, manager.ErrLocalLogoutRequired) && c.network != nil {
			_ = c.network.Disable()
		}
		return nil, err
	}
	outcome, ok := result.(v2board.PortalActionOutcome)
	if !ok {
		return result, nil
	}
	if outcome.Reapply {
		if applyErr := c.applyLocked(ctx, ""); applyErr != nil {
			c.manager.CommitLogin()
			if !wasEnabled && c.network != nil {
				_ = c.network.Disable()
			}
			_ = c.manager.DisableProxy(ctx)
			return nil, fmt.Errorf("%w: security update succeeded but runtime apply failed: %v", manager.ErrLocalLogoutRequired, applyErr)
		}
		c.manager.CommitLogin()
	}
	if outcome.LocalLogout {
		var cleanupErr error
		if c.network != nil {
			cleanupErr = c.network.Disable()
		}
		if err := c.manager.Logout(ctx); err != nil && cleanupErr == nil {
			cleanupErr = err
		}
		if cleanupErr != nil {
			return nil, fmt.Errorf("%w: %v", manager.ErrLocalLogoutRequired, cleanupErr)
		}
	}
	return outcome, nil
}

// GuestConfig returns the public site configuration for the login page.
func (c *Controller) QuickLogin(ctx context.Context) (string, error) {
	return c.manager.QuickLogin(ctx)
}

func (c *Controller) GuestConfig(ctx context.Context) (*v2board.GuestConfig, error) {
	return c.manager.GuestConfig(ctx)
}

// Register creates a new panel account.
func (c *Controller) Register(ctx context.Context, email, password, inviteCode, emailCode string) error {
	return c.manager.Register(ctx, email, password, inviteCode, emailCode)
}

// Forget resets a panel account password after verification.
func (c *Controller) Forget(ctx context.Context, email, password, emailCode string) error {
	return c.manager.Forget(ctx, email, password, emailCode)
}

// SendEmailVerify requests a one-time verification code.
func (c *Controller) SendEmailVerify(ctx context.Context, email string, isForget bool) error {
	return c.manager.SendEmailVerify(ctx, email, isForget)
}

// OAuthURL returns the provider authorization URL.
func (c *Controller) OAuthURL(ctx context.Context, kind, redirect string) (string, error) {
	return c.manager.OAuthURL(ctx, kind, redirect)
}

// OAuthComplete validates and binds an external OAuth auth_data.
func (c *Controller) OAuthComplete(ctx context.Context, authData string) (string, error) {
	return c.manager.OAuthComplete(ctx, authData)
}

// Servers returns the sanitized server list with unlock results.
func (c *Controller) Servers(ctx context.Context) ([]v2board.ServerUnlock, error) {
	return c.manager.Servers(ctx)
}

// PortalShop returns only the shop sections (plans/methods/coupons/orders).
func (c *Controller) PortalShop(ctx context.Context) (v2board.PortalOverview, error) {
	return c.manager.PortalShop(ctx)
}

// PortalPlans returns only the plan list.
func (c *Controller) PortalPlans(ctx context.Context) ([]map[string]any, error) {
	return c.manager.PortalPlans(ctx)
}

// PortalUserBrief returns user info + live subscription.
func (c *Controller) PortalUserBrief(ctx context.Context) (v2board.PortalOverview, error) {
	return c.manager.PortalUserBrief(ctx)
}

// PortalTelegram returns live Telegram bot/community config.
func (c *Controller) PortalTelegram(ctx context.Context) (map[string]any, error) {
	return c.manager.PortalTelegram(ctx)
}

// UploadTicketImage uploads a ticket image through the panel.
func (c *Controller) UploadTicketImage(ctx context.Context, filename string, content []byte) (string, error) {
	return c.manager.UploadTicketImage(ctx, filename, content)
}

// PortalSection fetches one sanitized portal section for lightweight refreshes.
func (c *Controller) PortalSection(ctx context.Context, name string) (any, error) {
	return c.manager.PortalSection(ctx, name)
}

// Invite returns the sanitized invite overview for the signed-in account.
func (c *Controller) Invite(ctx context.Context) (map[string]any, error) {
	return c.manager.Invite(ctx)
}

// InviteDetails returns sanitized invitation registration records.
func (c *Controller) InviteDetails(ctx context.Context) ([]v2board.InviteDetail, error) {
	return c.manager.InviteDetails(ctx)
}

// SiteRoot returns the public site root for open-in-new-tab links.
func (c *Controller) SiteRoot(ctx context.Context) string {
	return c.manager.PortalSiteRoot(ctx)
}

// BrandLogo returns the locally cached brand logo bytes.
func (c *Controller) BrandLogo() ([]byte, error) {
	return c.manager.BrandLogo()
}

// DevModeVerify checks a developer-mode password (FlClash-compatible hash).
func (c *Controller) DevModeVerify(password string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dev == nil {
		return false, errors.New("orchestrator: verification mode is not configured")
	}
	return c.dev.Verify(password)
}

// DevModeSetPassword sets a new developer-mode password.
func (c *Controller) DevModeSetPassword(password string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dev == nil {
		return errors.New("orchestrator: verification mode is not configured")
	}
	return c.dev.SetPassword(password)
}

// DevModeStatus reports whether a custom developer password is configured.
func (c *Controller) DevModeStatus() (devmode.ConfigDocument, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dev == nil {
		return devmode.ConfigDocument{HasPassword: false}, nil
	}
	return c.dev.Describe()
}

func (c *Controller) PortalTicket(ctx context.Context, ticketID int) (v2board.TicketDetail, error) {
	return c.manager.PortalTicket(ctx, ticketID)
}

// PortalOrderStatus refreshes the encrypted subscription once the panel has
// finished provisioning a paid order, then reapplies it if proxying is active.
func (c *Controller) PortalOrderStatus(ctx context.Context, tradeNo string) (v2board.OrderStatus, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	status, err := c.manager.PortalOrderStatus(ctx, tradeNo)
	if err != nil || status.Status != 3 {
		return status, err
	}
	if _, ok := c.refreshed[status.TradeNo]; !ok {
		if err := c.manager.RefreshSubscription(ctx); err != nil {
			return status, err
		}
		// 去重表只用于防止同一订单重复刷新，超过上限整体清空即可
		// （清空最多导致一次多余的刷新，不会造成不一致）。
		if len(c.refreshed) > 256 {
			c.refreshed = map[string]struct{}{}
		}
		c.refreshed[status.TradeNo] = struct{}{}
	}
	if c.manager.Snapshot().ProxyEnabled {
		if err := c.applyLocked(ctx, ""); err != nil {
			return status, err
		}
	}
	return status, nil
}

// Login binds or reauthenticates the panel account, applies its subscription,
// and only then enables transparent traffic interception. The returned expiry
// (Unix seconds, 0 = no panel expiry) mirrors the panel session TTL.
func (c *Controller) Login(ctx context.Context, email, password string, privateDevice *bool) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	expiresAt, err := c.manager.Login(ctx, email, password, privateDevice)
	if err != nil {
		return 0, err
	}
	// 订阅抓取与应用由 web 层登录后的后台 RefreshSubscription 完成，
	// 登录认证本身快速返回（与 FlClash 一致：订阅下载不阻塞登录）。
	c.manager.CommitLogin()
	return expiresAt, nil
}

// RefreshSubscription downloads encrypted subscription data, applies it, then
// keeps the existing network interception active.
func (c *Controller) RefreshSubscription(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.manager.RefreshSubscription(ctx); err != nil {
		return err
	}
	if !c.manager.Snapshot().ProxyEnabled {
		return nil
	}
	return c.applyLocked(ctx, "")
}

// SetProxyEnabled changes traffic interception without changing panel login or
// encrypted subscription state. Turning interception off only detaches the
// firewall; the core keeps the proxy config so groups/nodes stay visible and
// the switch can be re-enabled instantly (matches FlClash behaviour).
func (c *Controller) SetProxyEnabled(ctx context.Context, enabled bool) error {
	return c.SetProxyScope(ctx, enabled, true, true)
}

// SetProxyScope changes interception and optionally the per-family scope. The
// family flags are persisted and used on the next enable; enabling with a
// family off leaves that family direct while the other stays proxied.
func (c *Controller) SetProxyScope(ctx context.Context, enabled, ipv4, ipv6 bool) error {
	// 订阅就绪守卫（对齐 FlClash「订阅未就绪时禁止开 VPN」，桌面 851e7e24）：
	// 内存里没有可用策略组时拒绝开启——空节点配置接管全屋流量等于全屋断网。
	// 只拦用户主动开启；开机自启/内核重启的重新应用走 applyLocked，不经过这里，
	// 「开关状态不被失败路径永久关掉」的既有设计不受影响。关闭永远放行。
	if enabled && !c.manager.SubscriptionReady() {
		return manager.ErrSubscriptionNotReady
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	prevEnabled, prevV4, prevV6 := c.manager.Snapshot().ProxyEnabled, func() bool { v4, _ := c.manager.ProxyScope(); return v4 }(), func() bool { _, v6 := c.manager.ProxyScope(); return v6 }()
	// Persist both the switch state and the family scope first.
	if err := c.manager.SetProxyEnabled(ctx, enabled); err != nil {
		return err
	}
	if err := c.manager.SetProxyScope(ipv4, ipv6); err != nil {
		return err
	}
	scopeChanged := (prevV4 != ipv4 || prevV6 != ipv6)
	if !enabled {
		if c.network != nil {
			// Detaching interception is best-effort and must never block the
			// switch turning off; re-enabling rebuilds rules idempotently.
			_ = c.network.Disable()
		}
		return nil
	}
	if scopeChanged && prevEnabled {
		// Scope changed while interception was on: rebuild rules so the new
		// family selection applies immediately (disable then enable).
		if c.network != nil {
			_ = c.network.Disable()
		}
	}
	if err := c.applyLocked(ctx, ""); err != nil {
		// 应用失败仅运行时回弹（不覆盖已持久化的 enabled=true）：
		// 下次启动/重开会自动重试，避免开关状态被失败路径永久关掉。
		c.manager.SetProxyEnabledRuntime(false)
		return err
	}
	return nil
}

// ProxyScope returns the current per-family interception flags (both on by
// default for legacy state).
func (c *Controller) ProxyScope() (bool, bool, error) {
	v4, v6 := c.manager.ProxyScope()
	return v4, v6, nil
}

// CommonPortsOnly returns whether interception is limited to well-known ports.
func (c *Controller) CommonPortsOnly() (bool, error) {
	return c.manager.CommonPortsOnly(), nil
}

// ClientPolicy returns the device allow/block lists persisted by the operator.
func (c *Controller) ClientPolicy() ([]string, []string, error) {
	allow, block := c.manager.ClientPolicy()
	return allow, block, nil
}

// SetClientPolicy persists the device allow/block lists and rebuilds the TProxy
// rules so the change applies without restarting the core.
func (c *Controller) SetClientPolicy(ctx context.Context, allow, block []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.manager.SetClientPolicy(allow, block); err != nil {
		return err
	}
	if !c.syncNetworkSettings() {
		return nil
	}
	return c.rebuildInterceptionLocked()
}

// P2PUDPThreshold returns the effective per-device UDP concurrency threshold
// (0 = P2P protection disabled).
func (c *Controller) P2PUDPThreshold() (int, error) {
	return c.manager.P2PUDPThreshold(), nil
}

// SetP2PUDPThreshold persists the threshold and rebuilds the rules when it moved.
func (c *Controller) SetP2PUDPThreshold(ctx context.Context, threshold int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	previous := c.manager.P2PUDPThreshold()
	if err := c.manager.SetP2PUDPThreshold(threshold); err != nil {
		return err
	}
	if previous == threshold {
		return nil
	}
	if !c.syncNetworkSettings() {
		return nil
	}
	return c.rebuildInterceptionLocked()
}

// SetCommonPortsOnly persists the port-scope switch and rebuilds the TProxy
// rules so the change applies immediately (no core restart). Turning it off
// restores "proxy every port", which lets P2P back into the core.
func (c *Controller) SetCommonPortsOnly(ctx context.Context, enabled bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	previous := c.manager.CommonPortsOnly()
	if err := c.manager.SetCommonPortsOnly(enabled); err != nil {
		return err
	}
	if previous == enabled {
		return nil
	}
	if !c.syncNetworkSettings() {
		return nil
	}
	return c.rebuildInterceptionLocked()
}

// syncNetworkSettings pushes settings that live in manager state but are read
// by the firewall script (port whitelist, fake-ip guard) into the network
// controller. A true result means the installed rules no longer match.
func (c *Controller) syncNetworkSettings() bool {
	if c.network == nil {
		return false
	}
	commonPortsOnly := c.manager.CommonPortsOnly()
	fakeIPv4, fakeIPv6 := c.manager.FakeIPRanges()
	settingsChanged := c.network.SetCommonPorts(firewall.CommonPortsFor(&commonPortsOnly))
	if c.network.SetFakeIPRanges(fakeIPv4, fakeIPv6) {
		settingsChanged = true
	}
	allow, block := c.manager.ClientPolicy()
	if parsed, err := firewall.ParseClientPolicy(allow, block); err == nil {
		if c.network.SetClientPolicy(parsed) {
			settingsChanged = true
		}
	}
	if c.network.SetP2PUDPThreshold(c.manager.P2PUDPThreshold()) {
		settingsChanged = true
	}
	return settingsChanged
}

// rebuildInterceptionLocked reinstalls TProxy rules from the values currently
// held by the network controller. Used after a settings-only change, which
// does not need the core config to be re-applied. A no-op while interception
// is off (the new values are picked up on the next enable).
func (c *Controller) rebuildInterceptionLocked() error {
	if c.network == nil || !c.manager.Snapshot().ProxyEnabled {
		return nil
	}
	v4, v6 := c.manager.ProxyScope()
	if err := c.network.Disable(); err != nil {
		return err
	}
	return c.network.Enable(v4, v6)
}

// SetProxyEnabledRuntime switches traffic interception without persisting the
// switch state. Used during core-restart fallback (detach while the old core
// stops, re-attach after the new core is up) so the saved user preference is
// never lost to a crash in the middle of a restart.
func (c *Controller) SetProxyEnabledRuntime(ctx context.Context, enabled bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.manager.SetProxyEnabledRuntime(enabled)
	if !enabled {
		if c.network != nil {
			_ = c.network.Disable()
		}
		return nil
	}
	return c.applyLocked(ctx, "")
}

// Ports returns the locally configured service ports (mixed/tproxy/dns/
// controller) for the dashboard status line.
func (c *Controller) Ports() map[string]uint16 {
	return c.manager.Ports()
}

// ApplySaved changes outbound mode if supplied and reapplies the saved config.
func (c *Controller) ApplySaved(ctx context.Context, mode string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.applyLocked(ctx, mode)
}

// Logout removes persisted panel configuration, replaces the active core
// configuration with an inert direct profile, and removes interception.
func (c *Controller) Logout(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.network != nil {
		_ = c.network.Disable()
	}
	return c.manager.Logout(ctx)
}

// Close removes traffic interception during graceful service shutdown.
func (c *Controller) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.p2p != nil {
		c.p2p.Stop()
	}
	if c.network == nil {
		return nil
	}
	return c.network.Disable()
}

func (c *Controller) applyLocked(ctx context.Context, mode string) error {
	if err := c.manager.ApplySaved(ctx, mode); err != nil {
		return err
	}
	if c.network == nil {
		return nil
	}
	// The applied config may have moved the fake-ip ranges (and the port switch
	// may have changed meanwhile), so push them before (re)installing rules.
	settingsChanged := c.syncNetworkSettings()
	// Keep interception off unless the user enabled it explicitly; login and
	// refresh only (re)apply the configuration. When enabled, only the
	// families selected by the user are intercepted.
	if c.manager.Snapshot().ProxyEnabled {
		v4, v6 := c.manager.ProxyScope()
		if settingsChanged {
			_ = c.network.Disable()
		}
		return c.network.Enable(v4, v6)
	}
	return c.network.Disable()
}
