package main

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/metacubex/mihomo/hub"
)

const (
	lfexpConfigSecretSize = 32
	lfexpConfigMACSize    = 16
	lfexpConfigMaxPayload = 16 << 20
	lfexpConfigContext    = "lfexp-config-ipc-v1"
)

var errLFExpConfigPayload = errors.New("invalid encrypted configuration payload")

// runLFExpEncryptedConfigSocket accepts newline-delimited Base64 payloads on a
// local Unix socket. Configuration is authenticated, decrypted, and applied
// directly from memory; this route never creates or reads config.yaml.
func runLFExpEncryptedConfigSocket(socketPath, secretPath string) error {
	if runtime.GOOS == "windows" {
		return errors.New("encrypted configuration socket is only supported on Unix")
	}
	validatedSocket, err := validateLFExpSocketPath(socketPath)
	if err != nil {
		return err
	}
	socketPath = validatedSocket
	secret, err := readLFExpConfigSecret(secretPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(socketPath), 0o700); err != nil {
		return fmt.Errorf("create socket directory: %w", err)
	}
	listener, err := openLFExpConfigListener(socketPath)
	if err != nil {
		return err
	}
	defer func() {
		_ = listener.Close()
		_ = os.Remove(socketPath)
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			return fmt.Errorf("accept socket connection: %w", err)
		}
		go handleLFExpConfigConnection(conn, secret)
	}
}

func validateLFExpSocketPath(path string) (string, error) {
	if !filepath.IsAbs(path) || filepath.Base(path) != "config.sock" {
		return "", errors.New("configuration socket must be an absolute config.sock path")
	}
	parent := filepath.Clean(filepath.Dir(path))
	owned := false
	for _, component := range strings.Split(parent, string(filepath.Separator)) {
		if component == "router-lfexp" || strings.HasPrefix(component, "router-lfexp-") {
			owned = true
			break
		}
	}
	if !owned {
		return "", errors.New("configuration socket directory is not project-owned")
	}
	for current := parent; current != string(filepath.Separator); current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("inspect configuration socket directory: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("configuration socket directory contains a symbolic link")
		}
	}
	return filepath.Join(parent, "config.sock"), nil
}

func handleLFExpConfigConnection(conn net.Conn, secret []byte) {
	defer func() { _ = conn.Close() }()
	if err := validateLFExpConfigPeer(conn); err != nil {
		_, _ = io.WriteString(conn, "ERR unauthorized peer\n")
		return
	}
	line, err := bufio.NewReader(io.LimitReader(conn, lfexpConfigMaxPayload+1)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		_, _ = io.WriteString(conn, "ERR read payload\n")
		return
	}
	if len(line) > lfexpConfigMaxPayload {
		_, _ = io.WriteString(conn, "ERR payload too large\n")
		return
	}
	configBytes, err := decryptLFExpConfig(secret, strings.TrimSpace(line))
	if err != nil {
		_, _ = io.WriteString(conn, "ERR invalid payload\n")
		return
	}
	if err := hub.Parse(configBytes); err != nil {
		_, _ = io.WriteString(conn, "ERR invalid configuration\n")
		return
	}
	_, _ = io.WriteString(conn, "OK\n")
}

func openLFExpConfigListener(socketPath string) (*net.UnixListener, error) {
	if err := os.Remove(socketPath); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("remove existing socket: %w", err)
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("listen on socket: %w", err)
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("restrict socket permissions: %w", err)
	}
	return listener, nil
}

func readLFExpConfigSecret(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("read secret metadata: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("secret file permissions must be 0600 or stricter")
	}
	secret, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read secret: %w", err)
	}
	// The secret is generated as exactly 32 random bytes. Never TrimSpace the
	// binary value: a random byte at either end may be a whitespace byte
	// (0x20, 0x09, 0x0a, 0x0d) and stripping it silently corrupts the key.
	if len(secret) != lfexpConfigSecretSize {
		return nil, errors.New("secret must contain exactly 32 bytes")
	}
	return secret, nil
}

func decryptLFExpConfig(secret []byte, encoded string) ([]byte, error) {
	if len(secret) != lfexpConfigSecretSize {
		return nil, errLFExpConfigPayload
	}
	payload, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(payload) < aes.BlockSize*2+lfexpConfigMACSize {
		return nil, errLFExpConfigPayload
	}
	macStart := len(payload) - lfexpConfigMACSize
	key := sha256.Sum256(append(append([]byte{}, secret...), []byte(lfexpConfigContext)...))
	macKey := sha256.Sum256(append(key[:], byte(1)))
	mac := hmac.New(sha256.New, macKey[:])
	_, _ = mac.Write(payload[:macStart])
	if !hmac.Equal(mac.Sum(nil)[:lfexpConfigMACSize], payload[macStart:]) {
		return nil, errLFExpConfigPayload
	}
	iv := payload[:aes.BlockSize]
	ciphertext := payload[aes.BlockSize:macStart]
	if len(ciphertext)%aes.BlockSize != 0 {
		return nil, errLFExpConfigPayload
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, errLFExpConfigPayload
	}
	plain := append([]byte{}, ciphertext...)
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, plain)
	padding := int(plain[len(plain)-1])
	if padding == 0 || padding > aes.BlockSize || padding > len(plain) {
		return nil, errLFExpConfigPayload
	}
	if !bytes.Equal(plain[len(plain)-padding:], bytes.Repeat([]byte{byte(padding)}, padding)) {
		return nil, errLFExpConfigPayload
	}
	return plain[:len(plain)-padding], nil
}
