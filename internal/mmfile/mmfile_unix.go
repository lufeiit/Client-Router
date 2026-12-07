//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly || solaris

package mmfile

import (
	"os"
	"syscall"
)

// open maps the file read-only (MAP_PRIVATE) and releases the descriptor.
// Returns nil view when the platform cannot mmap (e.g. empty or special
// files) so the caller can fall back to a plain read.
func open(f *os.File) (*View, error) {
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Size() <= 0 {
		return nil, nil
	}
	data, err := syscall.Mmap(int(f.Fd()), 0, int(fi.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		return nil, err
	}
	// The mapping stays valid after the descriptor is closed; release the fd
	// now so long-lived views do not accumulate file descriptors.
	_ = f.Close()
	return &View{data: data}, nil
}

func close(v *View) error {
	if v == nil || v.data == nil {
		return nil
	}
	return syscall.Munmap(v.data)
}
