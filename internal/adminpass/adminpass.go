// Package adminpass stores the user-chosen management verification password
// (the second factor for strict mode) as a salted hash in the protected state
// directory.
//
// 这是「严格模式」的第二因子，与验证模式的密码完全独立：后者是运营方
// （站点主）独有的，而管理验证密码由路由器的使用者自己设置、自己保管。
// 哈希为随机盐 + SHA-256，存放在受保护数据目录（0600），绝不存明文。
package adminpass

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"router-lfexp/internal/pathguard"
)

const (
	passwordFile   = "adminpass.hash"
	minPasswordLen = 6
)

// Store owns the verification password file inside the protected state dir.
type Store struct {
	mu   sync.Mutex
	path string
}

// Open validates and prepares the password file location.
func Open(dataDir string) (*Store, error) {
	clean, err := pathguard.ValidateDirectory(dataDir)
	if err != nil {
		return nil, fmt.Errorf("adminpass: invalid data directory: %w", err)
	}
	return &Store{path: filepath.Join(clean, passwordFile)}, nil
}

// HasPassword reports whether a verification password has been configured.
func (s *Store) HasPassword() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.read()
	if err != nil {
		return false, err
	}
	return record != "", nil
}

// Set stores the salted hash of a new password. When a password already
// exists, the current one must be presented first — a hijacked browser session
// (the auto-resumed LAN session) must not silently replace the second factor.
func (s *Store) Set(password, current string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.read()
	if err != nil {
		return err
	}
	if record != "" {
		salt, hash, ok := splitRecord(record)
		if !ok || !equal(salt, hash, current) {
			return errors.New("adminpass: current verification password is required")
		}
	}
	password = strings.TrimSpace(password)
	if len(password) < minPasswordLen {
		return fmt.Errorf("adminpass: password must be at least %d characters", minPasswordLen)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("adminpass: generate salt: %w", err)
	}
	encoded := "v1:" + hex.EncodeToString(salt) + ":" + hex.EncodeToString(hash(salt, password))
	return os.WriteFile(s.path, []byte(encoded+"\n"), 0o600)
}

// Verify reports whether the password matches the stored hash.
func (s *Store) Verify(password string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.read()
	if err != nil {
		return false, err
	}
	if record == "" {
		// 未设置验证密码：任何输入都不通过（严格模式开启前置校验会先要求设置）。
		return false, nil
	}
	salt, hash, ok := splitRecord(record)
	if !ok {
		return false, nil
	}
	return equal(salt, hash, password), nil
}

func (s *Store) read() (string, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("adminpass: read password hash: %w", err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func splitRecord(record string) ([]byte, []byte, bool) {
	parts := strings.Split(record, ":")
	if len(parts) != 3 || parts[0] != "v1" {
		return nil, nil, false
	}
	salt, err1 := hex.DecodeString(parts[1])
	hash, err2 := hex.DecodeString(parts[2])
	if err1 != nil || err2 != nil || len(salt) == 0 || len(hash) != sha256.Size {
		return nil, nil, false
	}
	return salt, hash, true
}

func hash(salt []byte, password string) []byte {
	digest := sha256.Sum256(append(append([]byte{}, salt...), []byte(password)...))
	return digest[:]
}

func equal(salt []byte, expected []byte, password string) bool {
	actual := hash(salt, password)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
