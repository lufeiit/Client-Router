package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestDecryptLFExpConfigMatchesRouterPayload(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	plain := []byte("mixed-port: 7890\n")
	payload, err := encryptLFExpConfigForTest(secret, plain)
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	got, err := decryptLFExpConfig(secret, payload)
	if err != nil {
		t.Fatalf("decryptLFExpConfig() error = %v", err)
	}
	if string(got) != string(plain) {
		t.Fatalf("decryptLFExpConfig() = %q, want %q", got, plain)
	}
}

func TestDecryptLFExpConfigRejectsTampering(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	payload, err := encryptLFExpConfigForTest(secret, []byte("mixed-port: 7890\n"))
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	tampered := payload[:len(payload)-1] + "A"
	if _, err := decryptLFExpConfig(secret, tampered); err == nil {
		t.Fatal("decryptLFExpConfig() accepted a tampered payload")
	}
}

func TestDecryptLFExpConfigRejectsInvalidPadding(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	payload, err := encryptLFExpConfigForTest(secret, []byte("mixed-port: 7890\n"))
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("DecodeString() error = %v", err)
	}
	raw[len(raw)-lfexpConfigMACSize-1] ^= 0x01
	payload = signLFExpConfigForTest(secret, raw[:len(raw)-lfexpConfigMACSize])
	if _, err := decryptLFExpConfig(secret, payload); !errors.Is(err, errLFExpConfigPayload) {
		t.Fatalf("decryptLFExpConfig() error = %v, want %v", err, errLFExpConfigPayload)
	}
}

func TestReadLFExpConfigSecretRejectsInsecureFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.secret")
	secret := []byte("0123456789abcdef0123456789abcdef")
	if err := os.WriteFile(path, secret, 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if _, err := readLFExpConfigSecret(path); err == nil {
		t.Fatal("readLFExpConfigSecret() accepted a 0644 secret file")
	}
}

func TestOpenLFExpConfigListenerRecreatesSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "router-lfexp", "config.sock")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("stale"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	listener, err := openLFExpConfigListener(path)
	if err != nil {
		t.Fatalf("openLFExpConfigListener() error = %v", err)
	}
	defer func() {
		_ = listener.Close()
		_ = os.Remove(path)
	}()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("socket permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestValidateLFExpConfigPeer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "router-lfexp", "config.sock")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := openLFExpConfigListener(path)
	if err != nil {
		t.Fatalf("openLFExpConfigListener() error = %v", err)
	}
	defer func() {
		_ = listener.Close()
		_ = os.Remove(path)
	}()
	accepted := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer func() { _ = conn.Close() }()
			err = validateLFExpConfigPeer(conn)
		}
		accepted <- err
	}()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer func() { _ = conn.Close() }()
	if err := <-accepted; err != nil {
		t.Fatalf("validateLFExpConfigPeer() error = %v", err)
	}
}

func TestValidateLFExpSocketPathRejectsArbitraryFile(t *testing.T) {
	if _, err := validateLFExpSocketPath("/etc/passwd"); err == nil {
		t.Fatal("validateLFExpSocketPath() accepted /etc/passwd")
	}
}

func encryptLFExpConfigForTest(secret, plain []byte) (string, error) {
	key := sha256.Sum256(append(append([]byte{}, secret...), []byte(lfexpConfigContext)...))
	macKey := sha256.Sum256(append(key[:], byte(1)))
	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	padding := aes.BlockSize - len(plain)%aes.BlockSize
	ciphertext := make([]byte, len(plain)+padding)
	copy(ciphertext, plain)
	for index := len(plain); index < len(ciphertext); index++ {
		ciphertext[index] = byte(padding)
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, ciphertext)
	payload := append(append([]byte{}, iv...), ciphertext...)
	_ = macKey
	return signLFExpConfigForTest(secret, payload), nil
}

func signLFExpConfigForTest(secret, payload []byte) string {
	key := sha256.Sum256(append(append([]byte{}, secret...), []byte(lfexpConfigContext)...))
	macKey := sha256.Sum256(append(key[:], byte(1)))
	mac := hmac.New(sha256.New, macKey[:])
	_, _ = mac.Write(payload)
	return base64.StdEncoding.EncodeToString(append(payload, mac.Sum(nil)[:lfexpConfigMACSize]...))
}
