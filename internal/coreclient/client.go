// Package coreclient sends authenticated configuration payloads to the local
// router-specific Mihomo configuration socket.
package coreclient

import (
	"bufio"
	"fmt"
	"net"
	"strings"

	"router-lfexp/internal/configcrypto"
)

// Apply encrypts config and waits for the local Mihomo core to confirm it was
// parsed successfully.
func Apply(socketPath string, secret, config []byte) error {
	payload, err := configcrypto.Encrypt(secret, config)
	if err != nil {
		return fmt.Errorf("encrypt configuration: %w", err)
	}
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		return fmt.Errorf("connect configuration socket: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := fmt.Fprintln(conn, payload); err != nil {
		return fmt.Errorf("send configuration: %w", err)
	}
	response, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return fmt.Errorf("read core response: %w", err)
	}
	if strings.TrimSpace(response) != "OK" {
		return fmt.Errorf("core rejected configuration: %s", strings.TrimSpace(response))
	}
	return nil
}
