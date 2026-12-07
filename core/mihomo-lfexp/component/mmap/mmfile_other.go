//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package mmap

import "os"

// MappedFile is a fallback for platforms without mmap support: it holds a
// plain in-memory copy so behaviour stays compatible.
type MappedFile struct {
	data []byte
}

// Open reads the file into memory (fallback, no mmap on this platform).
func Open(path string) (*MappedFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &MappedFile{data: data}, nil
}

// Bytes returns the in-memory byte slice.
func (m *MappedFile) Bytes() []byte { return m.data }

// Len returns the length in bytes.
func (m *MappedFile) Len() int { return len(m.data) }

// Close releases the in-memory copy. The slice must not be used afterwards.
func (m *MappedFile) Close() error {
	m.data = nil
	return nil
}
