// Package mmfile provides read-only memory-mapped file access with a
// portable fallback. Files are mapped lazily by the kernel; under memory
// pressure the backing pages can be evicted instead of pinning a resident
// copy, which matters on low-RAM router devices. Callers must Close the
// mapped view once they are done with it.
package mmfile

import (
	"io"
	"os"
)

// View is a read-only file view. Bytes is only valid until Close.
type View struct {
	data []byte
	file *os.File // nil after Open (fd released); non-nil only in fallback mode
}

// Open maps path read-only and releases the descriptor immediately (the
// mapping itself stays valid). On platforms without mmap it falls back to a
// plain read of the whole file so the API stays uniform.
func Open(path string) (*View, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	view, err := open(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if view == nil {
		// Fallback: read the file into memory (non-mmap platform).
		data, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		return &View{data: data}, nil
	}
	return view, nil
}

// Bytes returns the file contents backed by the mapping (or the fallback
// buffer). Do not use after Close.
func (v *View) Bytes() []byte { return v.data }

// Len returns the number of bytes in the view.
func (v *View) Len() int { return len(v.data) }

// Close releases the mapping (or the fallback buffer).
func (v *View) Close() error {
	if v == nil {
		return nil
	}
	err := close(v)
	v.data = nil
	v.file = nil
	return err
}
