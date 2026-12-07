// Package state persists router metadata without retaining plaintext secrets
// or subscriptions on disk.
package state

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"router-lfexp/internal/pathguard"

	"router-lfexp/internal/configcrypto"
)

const (
	secretFileName = "config.secret"
	stateFileName  = "state.enc"
	stateContext   = "lfexp-router-state-v1"
)

// RouterState is the encrypted persistent state for one router installation.
// All fields are encrypted before state.enc is written to disk.
type RouterState struct {
	SchemaVersion int               `json:"schema_version"`
	DeviceID      string            `json:"device_id"`
	CreatedAt     time.Time         `json:"created_at"`
	Site          SiteState         `json:"site"`
	Auth          AuthState         `json:"auth"`
	Subscription  SubscriptionState `json:"subscription"`
	Runtime       RuntimeState      `json:"runtime"`
}

// UserAgentPreset is a remote-config user agent preset; the first non-empty
// value is what the panel expects (e.g. LFExp-lufeicloud/1.0.0).
type UserAgentPreset struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// SiteState retains only the data needed to find the current panel API and to
// enforce its published client version policy.
type SiteState struct {
	RemoteConfigURLs []string `json:"remote_config_urls"`
	RemoteConfigKey  string   `json:"remote_config_key"`
	APISites         []string `json:"api_sites"`
	SiteName         string   `json:"site_name"`
	SiteNameZh       string   `json:"site_name_zh"`
	Logo             string   `json:"logo"`
	UserAgent        string   `json:"user_agent"`
	MinimumVersion   string   `json:"minimum_version"`
	// DownloadURL/LatestVersion 来自面板 getVersion 的 router_download_url /
	// router_version：前者是升级包地址（与用户手动下载的是同一个），后者是
	// 最新已发布版本，用于"有新版本"提示。
	DownloadURL   string            `json:"download_url"`
	LatestVersion string            `json:"latest_version,omitempty"`
	UserAgents    []UserAgentPreset `json:"user_agents,omitempty"`
	// MinLatencyMs/LatencyReducePct come from the remote site config and drive
	// the UI latency display compression (FlClash displayDelay behaviour).
	MinLatencyMs     string `json:"min_latency_threshold_ms"`
	LatencyReducePct string `json:"latency_reduction_pct"`
	// APIPaths 是 OSS 远程配置下发的面板接口路径覆盖表（键为 FlClash
	// api_paths.dart 的规范键，如 login/getSubscribe）。空表 = 全部走默认路径。
	// 面板换接口路径时 FlClash 全平台跟随，路由端必须同源解析，否则登录/订阅
	// 会整体 404。只在 v2board.fetchRemoteSite 解析时写入（已清洗非法值）。
	APIPaths map[string]string `json:"api_paths,omitempty"`
}

// AuthState retains session credentials after the v2board integration phase.
// The user password is deliberately never stored.
type AuthState struct {
	Email           string `json:"email"`
	AuthData        string `json:"auth_data"`
	SubscriptionKey string `json:"subscription_key"`
	AuthenticatedAt int64  `json:"authenticated_at"`
	// PrivateDevice reports the login-time "private device" flag (panel issues
	// a 7-day session when set, 24-hour otherwise); ExpiresAt is the panel
	// returned Unix expiry (0 = panel did not enable expiry).
	PrivateDevice bool  `json:"private_device,omitempty"`
	ExpiresAt     int64 `json:"expires_at,omitempty"`
}

// SubscriptionState retains only the encrypted subscription response and the
// metadata required to decrypt it. Plaintext YAML must never be persisted.
type SubscriptionState struct {
	Ciphertext     string         `json:"ciphertext"`
	IV             string         `json:"iv"`
	ContentSHA     string         `json:"content_sha"`
	UserInfo       string         `json:"user_info"`
	FetchedAt      int64          `json:"fetched_at"`
	ForceUpdate    bool           `json:"force_update"`
	MinimumVersion string         `json:"minimum_version"`
	ResetDay       int            `json:"reset_day"`
	Chatwoot       map[string]any `json:"chatwoot,omitempty"`
}

// SubscriptionReuseWindow is how long a fetched subscription is reused when the
// same account signs in again, instead of downloading it a second time.
const SubscriptionReuseWindow = 24 * time.Hour

// Fresh reports whether the subscription has content and was fetched within
// maxAge.
func (s SubscriptionState) Fresh(maxAge time.Duration) bool {
	if s.Ciphertext == "" || s.FetchedAt <= 0 {
		return false
	}
	return time.Since(time.Unix(s.FetchedAt, 0)) < maxAge
}

// RuntimeState contains local preferences that influence in-memory config
// assembly. It cannot contain the final Mihomo YAML.
type RuntimeState struct {
	OutboundMode string `json:"outbound_mode"`
	ProxyEnabled bool   `json:"proxy_enabled"`
	// ProxyIPv4/ProxyIPv6 control which address families are intercepted by
	// the TProxy firewall (default both on). Pointers so an older state file
	// (nil) resolves to "on"; JSON false never appears in old files.
	ProxyIPv4 *bool `json:"proxy_ipv4,omitempty"`
	ProxyIPv6 *bool `json:"proxy_ipv6,omitempty"`
	// CommonPortsOnly, when true (the default, also for legacy state), makes
	// the TProxy rules only intercept well-known ports so P2P/random high-port
	// traffic never reaches the core. A router running P2P on UDP used to open
	// thousands of transparent sockets and exhaust memory.
	CommonPortsOnly *bool `json:"common_ports_only,omitempty"`
	// FakeIPCIDR4/FakeIPCIDR6 cache the effective fake-ip ranges of the last
	// applied core config so the firewall can guard them (the panel may send a
	// non-default range). Empty = that family carries no fake-ip.
	FakeIPCIDR4 string `json:"fake_ip_cidr4,omitempty"`
	FakeIPCIDR6 string `json:"fake_ip_cidr6,omitempty"`
	// ClientAllow/ClientBlock restrict which LAN devices may use the proxy.
	// Entries may be IPv4/IPv6 addresses, CIDRs, or MAC addresses (a MAC entry
	// covers both families). An empty allow list proxies every device except
	// the blocked ones.
	ClientAllow []string `json:"client_allow,omitempty"`
	ClientBlock []string `json:"client_block,omitempty"`
	// P2PUDPThreshold is the per-device UDP concurrency above which a device is
	// treated as P2P/download traffic and its UDP bypasses the core. nil keeps
	// the built-in default, 0 disables the protection.
	P2PUDPThreshold *int `json:"p2p_udp_threshold,omitempty"`
	// Memory tuning overrides (empty = built-in defaults). These are
	// user-adjustable from the web UI with hard lower bounds enforced at
	// save time so the process cannot be configured into an unusable state.
	CoreMemLimitMB int `json:"core_mem_limit_mb,omitempty"` // >= 32, 0 = default 64
	CoreGOGC       int `json:"core_gogc,omitempty"`         // 0 = default 50; clamp 20..200
	WebMemLimitMB  int `json:"web_mem_limit_mb,omitempty"`  // >= 16, 0 = default 32
	WebGOGC        int `json:"web_gogc,omitempty"`          // 0 = default 50; clamp 20..200
	// GeoMode selects the geo database size: "" = full (default),
	// "lite" = compact geoip/geosite (~<1MB total, ShellCrash style),
	// "cn" = China-only rule sets (smallest, ~0.7MB).
	GeoMode string `json:"geo_mode,omitempty"`
	// CloseStaleOnSwitch tears down the previous connections of the policy
	// group whose node the user just switched, so the change takes effect
	// immediately instead of waiting for the old flows to drain. Pointer so an
	// older state file (nil) resolves to "on", matching the client default.
	CloseStaleOnSwitch *bool `json:"close_stale_on_switch,omitempty"`
	// LocalHosts maps domain names to LAN addresses the core DNS answers locally
	// (mihomo top-level "hosts"). The firewall redirects LAN udp/tcp 53 into the
	// core DNS, so LAN clients resolve these names even when they are configured
	// with a public resolver (DoH/DoT excepted).
	LocalHosts map[string]string `json:"local_hosts,omitempty"`
	// StrictMode turns on secondary verification (developer password) for
	// sensitive management endpoints (one-click update, portal account
	// actions, logout, selftest, core restart, and turning strict mode back
	// off). Default off: the panel assumes a trusted home LAN; strict mode is
	// the opt-in for LANs with guest/IoT devices.
	StrictMode bool `json:"strict_mode,omitempty"`
}

// Store owns one router installation state directory.
type Store struct {
	dir string
}

// Open creates a store for dir. State files are created lazily by LoadOrInit.
func Open(dir string) (*Store, error) {
	clean, err := pathguard.ValidateDirectory(dir)
	if err != nil {
		return nil, fmt.Errorf("state: invalid data directory: %w", err)
	}
	return &Store{dir: clean}, nil
}

// Dir returns the persistent router state directory.
func (s *Store) Dir() string { return s.dir }

// SecretPath returns the local core payload secret path.
func (s *Store) SecretPath() string { return filepath.Join(s.dir, secretFileName) }

// LoadOrInit creates the protected state directory and returns existing state,
// or creates a new state using a stable hardware or system identifier.
func (s *Store) LoadOrInit() (*RouterState, error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, fmt.Errorf("state: create data directory: %w", err)
	}
	if err := os.Chmod(s.dir, 0o700); err != nil {
		return nil, fmt.Errorf("state: restrict data directory: %w", err)
	}
	secret, err := s.loadOrCreateSecret()
	if err != nil {
		return nil, err
	}
	statePath := filepath.Join(s.dir, stateFileName)
	if _, err := os.Stat(statePath); err == nil {
		return s.load(secret)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("state: inspect encrypted state: %w", err)
	}

	deviceID, err := deriveDeviceID(secret)
	if err != nil {
		return nil, err
	}
	initial := &RouterState{
		SchemaVersion: 3,
		DeviceID:      deviceID,
		CreatedAt:     time.Now().UTC(),
		Runtime: RuntimeState{
			OutboundMode: "split",
			ProxyEnabled: false,
		},
	}
	if err := s.save(secret, initial); err != nil {
		return nil, err
	}
	return initial, nil
}

// Save encrypts state with the installation secret before replacing state.enc.
func (s *Store) Save(next *RouterState) error {
	if next == nil || next.DeviceID == "" {
		return errors.New("state: device ID is required")
	}
	secret, err := s.loadOrCreateSecret()
	if err != nil {
		return err
	}
	return s.save(secret, next)
}

// LoadSecret returns a copy of the 32-byte installation secret for the local
// core configuration channel. Callers must not log or persist this value.
func (s *Store) LoadSecret() ([]byte, error) {
	secret, err := s.loadOrCreateSecret()
	if err != nil {
		return nil, err
	}
	return append([]byte{}, secret...), nil
}

// LoadControllerSecret derives a distinct localhost Controller bearer token
// from the installation secret. It is never written separately or returned to
// the LAN browser.
func (s *Store) LoadControllerSecret() (string, error) {
	secret, err := s.loadOrCreateSecret()
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append(append([]byte{}, secret...), []byte("lfexp-controller-v1")...))
	return hex.EncodeToString(digest[:]), nil
}

// ClearUserState removes account authentication, subscription, and local
// proxy-mode settings while retaining encrypted site bootstrap metadata so a
// logged-out user can authenticate again through the LAN Web UI.
func (s *Store) ClearUserState(current *RouterState) error {
	if current == nil || current.DeviceID == "" {
		return errors.New("state: device ID is required")
	}
	current.Auth = AuthState{}
	current.Subscription = SubscriptionState{}
	current.Runtime = RuntimeState{OutboundMode: "split", ProxyEnabled: false}
	return s.Save(current)
}

// ReadPrivateValue loads non-empty bootstrap input from a file whose
// permissions are 0600 or stricter. It is intended for site configuration
// keys supplied at installation time, never for the panel password.
func (s *Store) ReadPrivateValue(path string) (string, error) {
	if err := checkPrivateFile(path); err != nil {
		return "", err
	}
	value, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("state: read private value: %w", err)
	}
	valueString := strings.TrimSpace(string(value))
	if valueString == "" {
		return "", errors.New("state: private value is empty")
	}
	return valueString, nil
}

func (s *Store) loadOrCreateSecret() ([]byte, error) {
	path := s.SecretPath()
	if data, err := os.ReadFile(path); err == nil {
		if err := checkPrivateFile(path); err != nil {
			return nil, err
		}
		if len(data) != 32 {
			return nil, errors.New("state: configuration secret must be 32 bytes")
		}
		return data, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("state: read configuration secret: %w", err)
	}
	secret := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, secret); err != nil {
		return nil, fmt.Errorf("state: generate configuration secret: %w", err)
	}
	if err := writePrivateFile(path, secret); err != nil {
		return nil, err
	}
	return secret, nil
}

func (s *Store) load(secret []byte) (*RouterState, error) {
	path := filepath.Join(s.dir, stateFileName)
	if err := checkPrivateFile(path); err != nil {
		return nil, err
	}
	encoded, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("state: read encrypted state: %w", err)
	}
	plain, err := configcrypto.DecryptWithContext(secret, stateContext, strings.TrimSpace(string(encoded)))
	legacy := false
	if err != nil {
		plain, err = configcrypto.Decrypt(secret, strings.TrimSpace(string(encoded)))
		if err != nil {
			return nil, fmt.Errorf("state: decrypt state: %w", err)
		}
		legacy = true
	}
	var current RouterState
	if err := json.Unmarshal(plain, &current); err != nil {
		return nil, fmt.Errorf("state: decode state: %w", err)
	}
	if current.DeviceID == "" {
		return nil, errors.New("state: unsupported or incomplete state")
	}
	if current.SchemaVersion == 1 {
		current.SchemaVersion = 2
		if current.Runtime.OutboundMode == "" {
			current.Runtime.OutboundMode = "split"
		}
		legacy = true
	}
	if current.SchemaVersion == 2 {
		current.SchemaVersion = 3
		current.Runtime.ProxyEnabled = current.Auth.AuthData != ""
		legacy = true
	}
	if current.SchemaVersion != 3 {
		return nil, errors.New("state: unsupported state schema")
	}
	if legacy {
		if err := s.save(secret, &current); err != nil {
			return nil, err
		}
	}
	return &current, nil
}

func (s *Store) save(secret []byte, next *RouterState) error {
	plain, err := json.Marshal(next)
	if err != nil {
		return fmt.Errorf("state: encode state: %w", err)
	}
	encoded, err := configcrypto.EncryptWithContext(secret, stateContext, plain)
	if err != nil {
		return fmt.Errorf("state: encrypt state: %w", err)
	}
	return writePrivateFile(filepath.Join(s.dir, stateFileName), []byte(encoded))
}

func deriveDeviceID(installationSecret []byte) (string, error) {
	for _, path := range []string{
		"/etc/machine-id",
		"/var/lib/dbus/machine-id",
		"/sys/class/dmi/id/product_uuid",
		"/proc/device-tree/serial-number",
		"/sys/firmware/devicetree/base/serial-number",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		identifier := strings.TrimSpace(string(data))
		if identifier == "" {
			continue
		}
		digest := sha256.Sum256([]byte("lfexp-router-device-v1|" + identifier))
		return hex.EncodeToString(digest[:16]), nil
	}
	// MAC 兜底（2026-11-01）：OpenWrt/小米/Padavan 这类固件常常既没有
	// /etc/machine-id 也没有 product_uuid，只剩网卡 MAC 稳定。缺了这层，
	// 重装会换掉 installationSecret（随机），同一台路由就被算成新设备 ——
	// 正是「升级/重装还要多算一台」的来源。
	for _, name := range []string{"br-lan", "eth0", "lan", "wan"} {
		if id := macIdentifier("/sys/class/net/" + name + "/address"); id != "" {
			digest := sha256.Sum256([]byte("lfexp-router-device-v1|" + id))
			return hex.EncodeToString(digest[:16]), nil
		}
	}
	if id := firstNonLoopbackMAC("/sys/class/net"); id != "" {
		digest := sha256.Sum256([]byte("lfexp-router-device-v1|" + id))
		return hex.EncodeToString(digest[:16]), nil
	}
	if len(installationSecret) != 32 {
		return "", errors.New("state: cannot derive a stable router device identifier")
	}
	digest := sha256.Sum256(append([]byte("lfexp-router-device-v1|installation:"), installationSecret...))
	return hex.EncodeToString(digest[:16]), nil
}

func writePrivateFile(path string, content []byte) error {
	dir := filepath.Dir(path)
	temporary, err := os.CreateTemp(dir, ".router-lfexp-*")
	if err != nil {
		return fmt.Errorf("state: create temporary file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("state: restrict temporary file: %w", err)
	}
	if _, err := temporary.Write(content); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("state: write temporary file: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("state: sync temporary file: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("state: close temporary file: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("state: replace private file: %w", err)
	}
	// rename 落盘后再 fsync 父目录，掉电时目录项才可靠（state.enc/secret 丢失可
	// 重建，但 secret 丢失意味着 state.enc 全部作废，值得多一次 fsync）。
	if dirHandle, err := os.Open(dir); err == nil {
		_ = dirHandle.Sync()
		_ = dirHandle.Close()
	}
	return nil
}

func checkPrivateFile(path string) error {
	// Lstat：符号链接一律拒绝（哪怕目标权限正确），避免状态目录被指向
	// 外部文件后权限检查形同虚设；同时要求必须是普通文件。
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("state: inspect private file: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("state: %s must be a regular file (no symbolic links)", path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("state: %s must have 0600 or stricter permissions", path)
	}
	return nil
}

// macIdentifier 读网卡 MAC；全 0 / 空 / 读不到一律返回空（视为不可用）。
func macIdentifier(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	mac := strings.ToLower(strings.TrimSpace(string(data)))
	if mac == "" || mac == "00:00:00:00:00:00" {
		return ""
	}
	return "mac:" + mac
}

// firstNonLoopbackMAC 扫 /sys/class/net，按名字排序取第一个非 lo 的可用 MAC，
// 保证同一台设备每次得到同一个值（不依赖目录遍历顺序）。
func firstNonLoopbackMAC(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Name() == "lo" {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		if id := macIdentifier(root + "/" + name + "/address"); id != "" {
			return id
		}
	}
	return ""
}
