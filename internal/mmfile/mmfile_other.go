//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris

package mmfile

import "os"

// open is unsupported on this platform; returning a nil view makes the
// caller use the portable ReadFile fallback in Open.
func open(_ *os.File) (*View, error) { return nil, nil }

func close(_ *View) error { return nil }
