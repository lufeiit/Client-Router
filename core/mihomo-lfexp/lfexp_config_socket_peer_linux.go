//go:build linux

package main

import (
	"errors"
	"fmt"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// validateLFExpConfigPeer accepts only a process running as the same Unix UID
// as the core. Socket permissions remain the first access-control boundary;
// SO_PEERCRED additionally rejects a connection before its payload is read.
func validateLFExpConfigPeer(conn net.Conn) error {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return errors.New("peer credential check requires a Unix connection")
	}
	rawConn, err := unixConn.SyscallConn()
	if err != nil {
		return fmt.Errorf("get peer socket: %w", err)
	}
	var peer *unix.Ucred
	var controlErr error
	if err := rawConn.Control(func(fd uintptr) {
		peer, controlErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return fmt.Errorf("inspect peer credential: %w", err)
	}
	if controlErr != nil {
		return fmt.Errorf("read peer credential: %w", controlErr)
	}
	if peer == nil || peer.Uid != uint32(os.Geteuid()) {
		return errors.New("peer UID does not match core UID")
	}
	return nil
}
