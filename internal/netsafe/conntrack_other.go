//go:build !linux

package netsafe

import "errors"

var errUnsupported = errors.New("netsafe: conntrack guard only supported on linux")

func readCounters() (int, int, error) { return 0, 0, errUnsupported }
func setLimit(int) error              { return errUnsupported }
func shortenTimeouts()                {}
func flush() error                    { return errUnsupported }

// memoryTotalBytes：非 Linux 平台读不到内存信息，返回 0（用保守默认值）。
func memoryTotalBytes() int64 { return 0 }
