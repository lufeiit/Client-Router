//go:build !linux

package main

import (
	"errors"
	"net"
)

// Router LFExp supports Linux router platforms only. Refuse configuration
// payloads on platforms that cannot provide Linux SO_PEERCRED semantics.
func validateLFExpConfigPeer(net.Conn) error {
	return errors.New("peer credential check is only supported on Linux")
}
