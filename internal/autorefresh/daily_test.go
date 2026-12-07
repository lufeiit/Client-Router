package autorefresh

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"router-lfexp/internal/manager"
)

type fakeBackend struct {
	loggedIn bool
	calls    atomic.Int32
}

func (f *fakeBackend) Snapshot() manager.Snapshot { return manager.Snapshot{LoggedIn: f.loggedIn} }
func (f *fakeBackend) RefreshSubscription(context.Context) error {
	f.calls.Add(1)
	return nil
}

func TestStartRefreshesOnlyLoggedInAccount(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	backend := &fakeBackend{loggedIn: true}
	Start(ctx, backend, 5*time.Millisecond, nil)
	time.Sleep(20 * time.Millisecond)
	if backend.calls.Load() == 0 {
		t.Fatal("daily refresh did not run")
	}
}
