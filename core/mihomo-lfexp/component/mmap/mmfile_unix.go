//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package mmap

import (
	"os"

	"golang.org/x/sys/unix"
)

// MappedFile is a read-only memory-mapped view of a file. Bytes() returns a
// view backed directly by the file pages (kernel can evict them under memory
// pressure) instead of a resident copy; Close unmaps it.
type MappedFile struct {
	data []byte
}

// Open maps the file read-only. The returned view does not hold a resident
// copy of the file contents; callers should Close it once parsing completes.
func Open(path string) (*MappedFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Size() == 0 {
		return &MappedFile{}, nil
	}
	data, err := unix.Mmap(int(f.Fd()), 0, int(fi.Size()), unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return nil, err
	}
	return &MappedFile{data: data}, nil
}

// Bytes returns the mapped byte slice backed by file pages.
func (m *MappedFile) Bytes() []byte { return m.data }

// Len returns the mapped length in bytes.
func (m *MappedFile) Len() int { return len(m.data) }

// Close unmaps the file. The slice returned by Bytes must not be used after
// Close.
func (m *MappedFile) Close() error {
	if m.data == nil {
		return nil
	}
	err := unix.Munmap(m.data)
	m.data = nil
	return err
}
