// Package devmode implements the developer-mode password used by the router
// Web UI, fully compatible with FlClash's DevMode hashing scheme so the same
// password unlocks both apps.
package devmode

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"router-lfexp/internal/pathguard"
)

const (
	salt = "flclash-dev-salt-v1"

	// DefaultHash is the SHA-256(salt:52823471) hash used until a custom
	// developer password is configured; it matches FlClash's built-in default.
	DefaultHash    = "47a7f2586950f81613e8c4a73542ba741ff65f241835cc01bb81f969cf2a7f04"
	passwordFile   = "devmode.hash"
	minPasswordLen = 4
)

// Lock owns the developer-mode password file inside the protected state dir.
type Lock struct {
	path string
}

// Open validates and prepares the password file location.
func Open(dataDir string) (*Lock, error) {
	clean, err := pathguard.ValidateDirectory(dataDir)
	if err != nil {
		return nil, fmt.Errorf("devmode: invalid data directory: %w", err)
	}
	return &Lock{path: filepath.Join(clean, passwordFile)}, nil
}

// Hash returns the FlClash-compatible SHA-256 hash for a password.
func Hash(password string) string {
	sum := sha256.Sum256([]byte(salt + ":" + password))
	return hex.EncodeToString(sum[:])
}

// IsDefaultPassword reports whether the password matches the built-in default
// (52823471), which is used until the user sets a custom developer password.
func IsDefaultPassword(password string) bool {
	return Hash(password) == DefaultHash
}

// Verify checks a password against the stored hash. When no custom password
// has been saved yet, the built-in default hash is accepted.
func (l *Lock) Verify(password string) (bool, error) {
	if len(password) < minPasswordLen {
		return false, nil
	}
	stored, err := l.read()
	if err != nil {
		return false, err
	}
	if stored == "" {
		return Hash(password) == DefaultHash, nil
	}
	return hashEqual(stored, Hash(password)), nil
}

// SetPassword stores the SHA-256 hash of a new developer password.
func (l *Lock) SetPassword(password string) error {
	password = strings.TrimSpace(password)
	if len(password) < minPasswordLen {
		return errors.New("devmode: password must be at least 4 characters")
	}
	hash := Hash(password)
	if err := os.WriteFile(l.path, []byte(hash+"\n"), 0o600); err != nil {
		return fmt.Errorf("devmode: write password hash: %w", err)
	}
	return nil
}

// HasCustomPassword reports whether a custom password has been configured.
func (l *Lock) HasCustomPassword() (bool, error) {
	stored, err := l.read()
	if err != nil {
		return false, err
	}
	return stored != "", nil
}

func (l *Lock) read() (string, error) {
	raw, err := os.ReadFile(l.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("devmode: read password hash: %w", err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func hashEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var result byte
	for i := 0; i < len(a); i++ {
		result |= a[i] ^ b[i]
	}
	return result == 0
}

// ConfigDocument is the JSON state kept for tests and diagnostics.
type ConfigDocument struct {
	HasPassword bool `json:"has_password"`
}

// Describe returns a safe JSON document for the Web UI status endpoint.
func (l *Lock) Describe() (ConfigDocument, error) {
	has, err := l.HasCustomPassword()
	if err != nil {
		return ConfigDocument{}, err
	}
	return ConfigDocument{HasPassword: has}, nil
}
