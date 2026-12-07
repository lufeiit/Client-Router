package lifecycle

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWaitForSocketAcceptsPrivateUnixSocket(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.sock")
	process := &CoreProcess{done: make(chan struct{})}
	go func() {
		time.Sleep(20 * time.Millisecond)
		if err := os.WriteFile(path, []byte("not a socket"), 0o600); err != nil {
			process.mu.Lock()
			process.err = err
			process.mu.Unlock()
			close(process.done)
			return
		}
		close(process.done)
	}()
	if err := waitForSocket(process, path, 100*time.Millisecond); err == nil {
		t.Fatal("waitForSocket() accepted a regular file")
	}
}
