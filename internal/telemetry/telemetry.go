// Package telemetry maintains a bounded in-memory view of private Mihomo
// traffic and redacted logs for the authenticated Router LFExp Web UI.
package telemetry

import (
	"context"
	"errors"
	"sync"
	"time"

	"router-lfexp/internal/controller"
	"router-lfexp/internal/safelog"
)

const maxLogs = 200

// Snapshot is browser-safe telemetry sampled from localhost Controller streams.
type Snapshot struct {
	Traffic     controller.Traffic      `json:"traffic"`
	Logs        []controller.Log        `json:"logs"`
	Connections []controller.Connection `json:"connections"`
	// Status carries live quota/proxy facts attached by the web handler, so the
	// JSON shape stays browser-safe and request-independent.
	Status map[string]any `json:"status,omitempty"`
}

// Collector reconnects to Controller streams and retains only the newest logs.
type Collector struct {
	mu          sync.RWMutex
	client      *controller.Client
	traffic     controller.Traffic
	logs        []controller.Log
	connections []controller.Connection
}

// New creates an initially empty telemetry collector.
func New(client *controller.Client) *Collector { return &Collector{client: client} }

// Start reconnects stream readers until ctx ends. No sample is persisted.
func (c *Collector) Start(ctx context.Context) {
	if c.client == nil {
		return
	}
	go c.keepTraffic(ctx)
	go c.keepLogs(ctx)
	go c.keepConnections(ctx)
}

// Snapshot returns copies of traffic and redacted log entries.
func (c *Collector) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	logs := append([]controller.Log{}, c.logs...)
	connections := append([]controller.Connection{}, c.connections...)
	return Snapshot{Traffic: c.traffic, Logs: logs, Connections: connections}
}

func (c *Collector) keepConnections(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		listCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		connections, err := c.client.Connections(listCtx)
		cancel()
		if err != nil {
			continue
		}
		c.mu.Lock()
		c.connections = connections
		c.mu.Unlock()
	}
}

func (c *Collector) keepTraffic(ctx context.Context) {
	for ctx.Err() == nil {
		err := c.client.StreamTraffic(ctx, func(sample controller.Traffic) {
			c.mu.Lock()
			c.traffic = sample
			c.mu.Unlock()
		})
		if !waitRetry(ctx, err) {
			return
		}
	}
}

func (c *Collector) keepLogs(ctx context.Context) {
	for ctx.Err() == nil {
		err := c.client.StreamLogs(ctx, func(entry controller.Log) {
			entry.Message = safelog.Redact(entry.Message)
			c.mu.Lock()
			c.logs = append(c.logs, entry)
			if len(c.logs) > maxLogs {
				c.logs = append([]controller.Log{}, c.logs[len(c.logs)-maxLogs:]...)
			}
			c.mu.Unlock()
		})
		if !waitRetry(ctx, err) {
			return
		}
	}
}

func waitRetry(ctx context.Context, err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return false
	}
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
