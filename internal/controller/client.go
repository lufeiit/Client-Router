// Package controller accesses the Mihomo Controller strictly through its
// loopback listener. Its bearer token never leaves lfrouterd.
package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client accesses the private localhost Mihomo Controller.
type Client struct {
	Address string
	Secret  string
	HTTP    *http.Client
}

// Status is safe to return to an authenticated LAN browser.
type Status struct {
	Reachable bool   `json:"reachable"`
	Version   string `json:"version"`
}

// Group is a browser-safe subset of a Mihomo policy group.
type Group struct {
	Name string   `json:"name"`
	Type string   `json:"type"`
	Now  string   `json:"now"`
	All  []string `json:"all"`
}

// Traffic is a one-second Controller traffic sample. Proxy* fields carry the
// proxy-only buckets (lastChain != DIRECT) delivered by the LFExp core.
type Traffic struct {
	Up             int64 `json:"up"`
	Down           int64 `json:"down"`
	UpTotal        int64 `json:"upTotal"`
	DownTotal      int64 `json:"downTotal"`
	ProxyUp        int64 `json:"proxyUp"`
	ProxyDown      int64 `json:"proxyDown"`
	ProxyUpTotal   int64 `json:"proxyUpTotal"`
	ProxyDownTotal int64 `json:"proxyDownTotal"`
}

// Log is a structured Mihomo log event without Controller credentials.
type Log struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

func (c *Client) Status(ctx context.Context) Status {
	var response struct {
		Version string `json:"version"`
	}
	if err := c.request(ctx, http.MethodGet, "/version", nil, &response); err != nil {
		return Status{}
	}
	return Status{Reachable: true, Version: response.Version}
}

// MemRaw 拉取内核内存治理快照（GET /mem），原样返回 JSON 交给上层组装。
// 解析放在调用方，避免控制器包与内核内部结构耦合。
func (c *Client) MemRaw(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	if err := c.request(ctx, http.MethodGet, "/mem", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// MemPreview 拉取「天花板取 ceilingMB 时的预计配额」（GET /mem/preview），
// 供 Web 让用户直观看到改动天花板会带来什么联动结果。
func (c *Client) MemPreview(ctx context.Context, ceilingMB int) (json.RawMessage, error) {
	path := "/mem/preview"
	if ceilingMB > 0 {
		path = fmt.Sprintf("/mem/preview?ceiling-mb=%d", ceilingMB)
	}
	var out json.RawMessage
	if err := c.request(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SessionShare mirrors the core's /mem → lfexp.share block: the TCP session
// sharing quota (Limit; 0 means one stream per session, the historical
// behaviour) plus the long-upload guard threshold (UpLimit, bytes; 0 = off).
type SessionShare struct {
	Limit     int   `json:"limit"`
	UpLimit   int64 `json:"up-limit"`
	UpStreams int   `json:"up-streams"`
}

// SessionShare reads the core's current sharing quota out of the /mem
// snapshot. Parsing lives here so the web layer does not depend on the core's
// internal structs.
func (c *Client) SessionShare(ctx context.Context) (SessionShare, error) {
	var snapshot struct {
		Lfexp struct {
			Share SessionShare `json:"share"`
		} `json:"lfexp"`
	}
	if err := c.request(ctx, http.MethodGet, "/mem", nil, &snapshot); err != nil {
		return SessionShare{}, err
	}
	return snapshot.Lfexp.Share, nil
}

// SetSessionShareLimit changes the sharing quota without restarting the core.
// The new value only affects streams opened afterwards, so the switch can be
// flipped back at any time. UpLimit is deliberately not sent: the core treats a
// missing field as "keep the current value", and the long-upload guard must not
// be reset as a side effect of toggling sharing.
func (c *Client) SetSessionShareLimit(ctx context.Context, limit int, upStreams ...int) (SessionShare, error) {
	var out SessionShare
	body := map[string]int{"limit": limit}
	if len(upStreams) > 0 {
		body["up-streams"] = upStreams[0]
	}
	if err := c.request(ctx, http.MethodPost, "/mem/share-limit", body, &out); err != nil {
		return SessionShare{}, err
	}
	return out, nil
}

// SetClockOffset 把校准后的时钟偏移下发给内核（毫秒，正数=本机比可信源慢），
// 返回内核实际生效值；0 = 恢复完全使用系统时间。
//
// 设备系统时间不对时 LFExp Hello 会落在服务端 30 秒窗口外，表现为所有节点都
// 不通；这里只把偏移交给内核，不改系统时钟。
func (c *Client) SetClockOffset(ctx context.Context, ms int64) (int64, error) {
	var out struct {
		Ms int64 `json:"ms"`
	}
	if err := c.request(ctx, http.MethodPost, "/lfexp/offset", map[string]int64{"ms": ms}, &out); err != nil {
		return 0, err
	}
	return out.Ms, nil
}

func (c *Client) Groups(ctx context.Context) ([]Group, error) {
	var response struct {
		Proxies map[string]struct {
			Type string   `json:"type"`
			Now  string   `json:"now"`
			All  []string `json:"all"`
		} `json:"proxies"`
	}
	if err := c.request(ctx, http.MethodGet, "/proxies", nil, &response); err != nil {
		return nil, err
	}
	groups := make([]Group, 0)
	for name, proxy := range response.Proxies {
		if len(proxy.All) != 0 {
			groups = append(groups, Group{Name: name, Type: proxy.Type, Now: proxy.Now, All: proxy.All})
		}
	}
	return groups, nil
}

func (c *Client) SetProxy(ctx context.Context, group, proxy string) error {
	return c.request(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), map[string]string{"name": proxy}, nil)
}

// CloseConnectionsByGroup asks the core to close every tracked connection that
// belongs to the named policy group. Switching a node only changes which
// outbound the group dials next; the flows already established keep running on
// the old node until they end, so the router calls this to make the switch
// immediate without disturbing other groups or direct traffic.
//
// Returns the number of connections the core closed. A core built before this
// endpoint existed answers 204 with no body, which reports zero closed
// connections instead of failing the switch.
func (c *Client) CloseConnectionsByGroup(ctx context.Context, group string) (int, error) {
	query := url.Values{"group": {group}}
	var response struct {
		Closed int `json:"closed"`
	}
	if err := c.request(ctx, http.MethodDelete, "/connections?"+query.Encode(), nil, &response); err != nil {
		return 0, err
	}
	return response.Closed, nil
}

func (c *Client) Delay(ctx context.Context, name, testURL string, timeout time.Duration) (uint16, error) {
	if timeout <= 0 || timeout > 15*time.Second {
		timeout = 5 * time.Second
	}
	if testURL == "" {
		testURL = "http://captive.apple.com/generate_204"
	}
	query := url.Values{
		"url":     {testURL},
		"timeout": {fmt.Sprintf("%d", timeout.Milliseconds())},
		// captive.apple.com/generate_204 answers 200; matching the expected
		// status avoids false timeouts that make every node look "very high
		// latency" (the path is named generate_204 but returns 200).
		"expected_status": {"200"},
	}
	var response struct {
		Delay uint16 `json:"delay"`
	}
	if err := c.request(ctx, http.MethodGet, "/proxies/"+url.PathEscape(name)+"/delay?"+query.Encode(), nil, &response); err != nil {
		return 0, err
	}
	return response.Delay, nil
}

// Connection is a browser-safe snapshot of one active core connection.
type Connection struct {
	ID       string         `json:"id"`
	Metadata map[string]any `json:"metadata"`
	Upload   int64          `json:"upload"`
	Download int64          `json:"download"`
	Start    string         `json:"start"`
	Chains   []string       `json:"chains"`
	Rule     string         `json:"rule"`
}

// Connections returns a bounded list of active connections (newest first).
func (c *Client) Connections(ctx context.Context) ([]Connection, error) {
	var response struct {
		Connections []struct {
			ID       string         `json:"id"`
			Metadata map[string]any `json:"metadata"`
			Upload   int64          `json:"upload"`
			Download int64          `json:"download"`
			Start    string         `json:"start"`
			Chains   []string       `json:"chains"`
			Rule     string         `json:"rule"`
		} `json:"connections"`
	}
	if err := c.request(ctx, http.MethodGet, "/connections", nil, &response); err != nil {
		return nil, err
	}
	result := make([]Connection, 0, len(response.Connections))
	for _, current := range response.Connections {
		result = append(result, Connection{
			ID:       current.ID,
			Metadata: current.Metadata,
			Upload:   current.Upload,
			Download: current.Download,
			Start:    current.Start,
			Chains:   current.Chains,
			Rule:     current.Rule,
		})
	}
	return result, nil
}

// StreamTraffic reads continuously streamed Controller traffic samples until
// ctx is canceled or the Controller disconnects.
func (c *Client) StreamTraffic(ctx context.Context, handle func(Traffic)) error {
	return c.stream(ctx, "/traffic", func(decoder *json.Decoder) error {
		for {
			var sample Traffic
			if err := decoder.Decode(&sample); err != nil {
				return err
			}
			handle(sample)
		}
	})
}

// StreamLogs reads structured info-and-above core logs until ctx is canceled.
func (c *Client) StreamLogs(ctx context.Context, handle func(Log)) error {
	return c.stream(ctx, "/logs?level=info&format=structured", func(decoder *json.Decoder) error {
		for {
			var entry Log
			if err := decoder.Decode(&entry); err != nil {
				return err
			}
			handle(entry)
		}
	})
}

func (c *Client) request(ctx context.Context, method, path string, input, output any) error {
	if c.Address == "" || c.Secret == "" {
		return fmt.Errorf("controller: address and secret are required")
	}
	var body *bytes.Reader
	if input == nil {
		body = bytes.NewReader(nil)
	} else {
		encoded, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("controller: encode request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://"+c.Address+path, body)
	if err != nil {
		return fmt.Errorf("controller: create request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.Secret)
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	response, err := httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("controller: request: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("controller: HTTP %d", response.StatusCode)
	}
	if output == nil || response.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(output); err != nil {
		return fmt.Errorf("controller: decode response: %w", err)
	}
	return nil
}

func (c *Client) stream(ctx context.Context, path string, consume func(*json.Decoder) error) error {
	if c.Address == "" || c.Secret == "" {
		return fmt.Errorf("controller: address and secret are required")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+c.Address+path, nil)
	if err != nil {
		return fmt.Errorf("controller: create stream request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.Secret)
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	response, err := httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("controller: stream request: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("controller: stream HTTP %d", response.StatusCode)
	}
	return consume(json.NewDecoder(response.Body))
}

// SanitizeName rejects control characters before a browser-supplied value is
// placed into a Controller URL or JSON request body.
func SanitizeName(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "\r\n\x00") {
		return "", false
	}
	return value, true
}
