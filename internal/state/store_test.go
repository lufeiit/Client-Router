package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSubscriptionFreshWindow(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name string
		sub  SubscriptionState
		want bool
	}{
		{"recent", SubscriptionState{Ciphertext: "x", FetchedAt: now.Add(-time.Hour).Unix()}, true},
		{"stale", SubscriptionState{Ciphertext: "x", FetchedAt: now.Add(-25 * time.Hour).Unix()}, false},
		{"empty", SubscriptionState{FetchedAt: now.Unix()}, false},
		{"never", SubscriptionState{}, false},
	}
	for _, tc := range cases {
		if got := tc.sub.Fresh(SubscriptionReuseWindow); got != tc.want {
			t.Errorf("%s: Fresh()=%v want %v", tc.name, got, tc.want)
		}
	}
}

func TestLoadOrInitCreatesEncryptedPrivateState(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	first, err := store.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit() error = %v", err)
	}
	second, err := store.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit() second error = %v", err)
	}
	if first.DeviceID == "" || first.DeviceID != second.DeviceID {
		t.Fatalf("device IDs = %q and %q, want one stable non-empty ID", first.DeviceID, second.DeviceID)
	}
	for _, path := range []string{store.SecretPath(), filepath.Join(store.Dir(), stateFileName)} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat(%q) error = %v", path, err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("permissions for %q = %o, want 600", path, info.Mode().Perm())
		}
	}
	encoded, err := os.ReadFile(filepath.Join(store.Dir(), stateFileName))
	if err != nil {
		t.Fatalf("ReadFile(state.enc) error = %v", err)
	}
	if strings.Contains(string(encoded), first.DeviceID) || strings.Contains(string(encoded), "schema_version") {
		t.Fatal("state.enc contains plaintext metadata")
	}
}

func TestLoadRejectsInsecureSecretPermissions(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if _, err := store.LoadOrInit(); err != nil {
		t.Fatalf("LoadOrInit() error = %v", err)
	}
	if err := os.Chmod(store.SecretPath(), 0o644); err != nil {
		t.Fatalf("Chmod() error = %v", err)
	}
	if _, err := store.LoadOrInit(); err == nil {
		t.Fatal("LoadOrInit() accepted an insecure secret file")
	}
}

func TestOpenRejectsProtectedSystemDirectory(t *testing.T) {
	if _, err := Open("/etc"); err == nil {
		t.Fatal("Open() accepted /etc")
	}
}

func TestSaveEncryptsAuthenticationAndSubscriptionState(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	current, err := store.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit() error = %v", err)
	}
	current.Site = SiteState{
		APISites:       []string{"https://panel.example.test/api"},
		UserAgent:      "LFExp-Router/1.0.0",
		MinimumVersion: "1.0.0",
	}
	current.Auth = AuthState{
		Email:           "router@example.test",
		AuthData:        "private-auth-data",
		SubscriptionKey: "private-subscription-key",
	}
	current.Subscription = SubscriptionState{
		Ciphertext: "encrypted-subscription-response",
		IV:         "0123456789abcdef0123456789abcdef",
		ContentSHA: "deadbeefdeadbeef",
	}
	current.Runtime.OutboundMode = "global"
	current.Runtime.ProxyEnabled = true
	if err := store.Save(current); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	reloaded, err := store.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit() error = %v", err)
	}
	if reloaded.Auth.AuthData != current.Auth.AuthData || reloaded.Runtime.OutboundMode != "global" || !reloaded.Runtime.ProxyEnabled {
		t.Fatalf("reloaded state = %#v, want encrypted fields preserved", reloaded)
	}
	encoded, err := os.ReadFile(filepath.Join(store.Dir(), stateFileName))
	if err != nil {
		t.Fatalf("ReadFile(state.enc) error = %v", err)
	}
	for _, value := range []string{
		"router@example.test",
		"private-auth-data",
		"private-subscription-key",
		"encrypted-subscription-response",
		"LFExp-Router/1.0.0",
	} {
		if strings.Contains(string(encoded), value) {
			t.Fatalf("state.enc contains plaintext %q", value)
		}
	}
}

func TestReadPrivateValueRejectsWidePermissions(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := os.MkdirAll(store.Dir(), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	path := filepath.Join(store.Dir(), "remote.key")
	if err := os.WriteFile(path, []byte("key"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if _, err := store.ReadPrivateValue(path); err == nil {
		t.Fatal("ReadPrivateValue() accepted a 0644 file")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("Chmod() error = %v", err)
	}
	value, err := store.ReadPrivateValue(path)
	if err != nil || value != "key" {
		t.Fatalf("ReadPrivateValue() = %q, %v", value, err)
	}
}

func TestClearUserStateRetainsOnlyInstallationIdentity(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	current, err := store.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit() error = %v", err)
	}
	deviceID := current.DeviceID
	current.Site.APISites = []string{"https://panel.example.test"}
	current.Auth.AuthData = "auth"
	current.Subscription.Ciphertext = "ciphertext"
	current.Runtime.OutboundMode = "global"
	current.Runtime.ProxyEnabled = true
	if err := store.ClearUserState(current); err != nil {
		t.Fatalf("ClearUserState() error = %v", err)
	}
	reloaded, err := store.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit() error = %v", err)
	}
	if reloaded.DeviceID != deviceID || reloaded.Auth.AuthData != "" || reloaded.Subscription.Ciphertext != "" || len(reloaded.Site.APISites) != 1 || reloaded.Runtime.OutboundMode != "split" || reloaded.Runtime.ProxyEnabled {
		t.Fatalf("reloaded state = %#v", reloaded)
	}
}
