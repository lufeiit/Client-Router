// Package autorefresh schedules subscription refresh outside HTTP handlers.
package autorefresh

import (
	"context"
	"time"

	"router-lfexp/internal/manager"
)

// Backend is the small management surface needed for daily subscription sync.
type Backend interface {
	Snapshot() manager.Snapshot
	RefreshSubscription(context.Context) error
}

// Start refreshes an authenticated subscription at interval. Initial login
// already refreshes immediately, so the first scheduled run occurs one full
// interval later. Report receives each attempted refresh result.
func Start(ctx context.Context, backend Backend, interval time.Duration, report func(error)) {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !backend.Snapshot().LoggedIn {
					continue
				}
				err := backend.RefreshSubscription(ctx)
				if report != nil {
					report(err)
				}
			}
		}
	}()
}
