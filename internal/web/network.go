package web

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// coreMixedPort matches the mihomo mixed-port injected by configbuilder; the
// network-detection card probes through it when interception is active so the
// reported country/IP reflects the proxy exit instead of the host.
const coreMixedPort = 7890

// detectCache remembers the last successful proxy-exit IP probe so /api/network-info
// can answer instantly (LAN IP/memory must not wait for the slow probe).
var (
	detectMu    sync.Mutex
	detectCache struct{ ip, country, code string }
)

func rememberDetect(ip, country, code string) {
	detectMu.Lock()
	defer detectMu.Unlock()
	detectCache.ip, detectCache.country, detectCache.code = ip, country, code
}

func cachedDetect() (ip, country, code string) {
	detectMu.Lock()
	defer detectMu.Unlock()
	return detectCache.ip, detectCache.country, detectCache.code
}

// handleNetworkInfo reports LAN IP and memory instantly (no slow probe), plus
// the last cached proxy-exit detection result when available.
func (s *Server) handleNetworkInfo(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	result := map[string]any{
		"lan_ip":    localIPv4(),
		"memory_mb": processRSSMB(),
		// 内核（mihomo-lfexp）进程与整机内存，供前端“内存信息”三行展示。
		"core_memory_mb": processCoreRSSMB(),
	}
	if ip6 := localIPv6(); ip6 != "" {
		result["lan_ip6"] = ip6
	}
	if usedMB, totalMB := systemMemMB(); totalMB > 0 {
		result["sys_memory_used_mb"] = usedMB
		result["sys_memory_total_mb"] = totalMB
	}
	if ip, country, code := cachedDetect(); ip != "" {
		result["wan_ip"] = ip
		result["country"] = country
		result["country_code"] = code
	}
	writeJSON(writer, http.StatusOK, result)
}

// handleNetworkDetect probes the proxy-exit IPs through multiple providers and
// caches the result, so the dashboard IP-address card can show 2x2 grid
// (UpaiYun/IPIP.NET direct IPv6 + IP.SB/IPIFY proxy IPv4) like OpenClash.
func (s *Server) handleNetworkDetect(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 30*time.Second)
	defer cancel()
	type outcome struct {
		name   string
		ip     string
		region string
	}
	results := make(chan outcome, len(ipProviders))
	var wg sync.WaitGroup
	for _, p := range ipProviders {
		p := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			ip, region := probeIPProvider(ctx, p)
			results <- outcome{name: p.name, ip: ip, region: region}
		}()
	}
	go func() { wg.Wait(); close(results) }()
	providers := map[string]any{}
	proxyRegion := ""
	for r := range results {
		if r.ip != "" {
			entry := map[string]any{"ip": r.ip}
			if r.region != "" {
				entry["region"] = r.region
				if r.name == "ipsb" {
					proxyRegion = r.region
				}
			}
			providers[r.name] = entry
		}
	}
	// 让 IPIFY 格也显示与 IP.SB 相同的代理出口地区（如图中 OpenClash）。
	if entry, ok := providers["ipify"].(map[string]any); ok {
		if _, has := entry["region"]; !has && proxyRegion != "" {
			entry["region"] = proxyRegion
		}
	}
	for _, p := range ipProviders {
		if entry, ok := providers[p.name].(map[string]any); ok {
			if ip, _ := entry["ip"].(string); ip != "" && p.name == "ipsb" {
				rememberDetect(ip, "", "")
			}
		}
	}
	result := map[string]any{"ok": true, "providers": providers}
	if ip, _, _ := cachedDetect(); ip != "" {
		result["wan_ip"] = ip
	}
	writeJSON(writer, http.StatusOK, result)
}

// ipProviders are the exit-IP services shown in the dashboard IP grid.
// upaiyun/ipipnet are queried directly (IPv6 families, like OpenClash), while
// ipsb/ipify go through the proxy exit so the grid shows both families.
var ipProviders = []struct {
	name     string
	url      string
	viaProxy bool
}{
	{"upaiyun", "https://v6.ip.zxinc.org/info.php?type=json", false},
	{"ipipnet", "https://myip.ipip.net/", false},
	{"ipsb", "https://api.ip.sb/geoip", true},
	{"ipify", "https://api.ipify.org?format=json", true},
}

// probeIPProvider queries one exit-IP service and extracts ip/region.
func probeIPProvider(ctx context.Context, p struct {
	name     string
	url      string
	viaProxy bool
}) (ip, region string) {
	transport := proxyTransport()
	var client *http.Client
	if p.viaProxy && transport != nil {
		client = &http.Client{Transport: transport, Timeout: 12 * time.Second}
	} else {
		// Direct query honors IPv6 (Happy Eyeballs may pick v4 first, so force
		// tcp6 for the v6-only endpoints; harmless for dual-stack ones).
		client = &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
					return (&net.Dialer{}).DialContext(ctx, "tcp6", addr)
				},
				TLSClientConfig:   &tls.Config{NextProtos: []string{"http/1.1"}},
				TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{},
				ForceAttemptHTTP2: false,
			},
			Timeout: 12 * time.Second,
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; RouterLFExp/1.0)")
	resp, err := client.Do(req)
	if err != nil {
		return "", ""
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil {
		return "", ""
	}
	switch p.name {
	case "upaiyun":
		// {"code":0,"data":{"myip":"...","location":"中国\t湖北省\t\t武汉市 中国移动\t公众宽带"}}
		var payload struct {
			Data struct {
				MyIP     string `json:"myip"`
				Location string `json:"location"`
			} `json:"data"`
		}
		if json.Unmarshal(body, &payload) == nil && payload.Data.MyIP != "" {
			ip = payload.Data.MyIP
			region = strings.Join(strings.Fields(payload.Data.Location), " ")
		}
	case "ipipnet":
		// 当前 IP：2409:...  来自于：中国 湖北 武汉  移动
		text := string(body)
		if i := strings.Index(text, "当前 IP："); i >= 0 {
			rest := text[i+len("当前 IP："):]
			if j := strings.Index(rest, "来自于："); j >= 0 {
				ip = strings.TrimSpace(rest[:j])
				region = strings.Join(strings.Fields(strings.TrimSpace(rest[j+len("来自于："):])), " ")
			}
		}
	case "ipsb":
		// {"ip":"...","country":"Hong Kong","organization":"Mejiro Network"}
		var payload map[string]any
		if json.Unmarshal(body, &payload) == nil {
			if v, ok := payload["ip"].(string); ok {
				ip = v
			}
			country, _ := payload["country"].(string)
			org, _ := payload["organization"].(string)
			region = strings.TrimSpace(strings.Join([]string{country, org}, " "))
		}
	case "ipify":
		var payload map[string]any
		if json.Unmarshal(body, &payload) == nil {
			if v, ok := payload["ip"].(string); ok {
				ip = v
			}
		}
	}
	return ip, region
}

// connectivityTargets are the sites the dashboard access-check card probes
// through the proxy exit, matching the OpenClash access-check layout.
var connectivityTargets = []struct {
	name string
	url  string
}{
	{"baidu", "https://www.baidu.com"},
	{"163music", "https://music.163.com"},
	{"github", "https://github.com"},
	{"youtube", "https://www.youtube.com"},
}

// handleConnectivity probes well-known sites through the proxy exit and
// returns per-site latency/ok so the dashboard can show which services are
// reachable (OpenClash-style access check). Each probe is HTTP GET with a
// short timeout; failures are reported as ok=false without failing the batch.
func (s *Server) handleConnectivity(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 20*time.Second)
	defer cancel()
	transport := proxyTransport()
	var client *http.Client
	if transport != nil {
		client = &http.Client{Transport: transport, Timeout: 8 * time.Second}
	} else {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	type outcome struct {
		name  string
		ok    bool
		delay int64 // milliseconds
	}
	results := make(chan outcome, len(connectivityTargets))
	for _, target := range connectivityTargets {
		target := target
		go func() {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.url, nil)
			if err != nil {
				results <- outcome{name: target.name}
				return
			}
			req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; RouterLFExp/1.0)")
			start := time.Now()
			resp, err := client.Do(req)
			elapsed := time.Since(start).Milliseconds()
			if err != nil {
				results <- outcome{name: target.name, ok: false, delay: elapsed}
				return
			}
			_ = resp.Body.Close()
			// Any HTTP status is "reachable" (site blocks bots with 403, etc.).
			results <- outcome{name: target.name, ok: true, delay: elapsed}
		}()
	}
	items := map[string]any{}
	for range connectivityTargets {
		select {
		case r := <-results:
			items[r.name] = map[string]any{"ok": r.ok, "latency_ms": r.delay}
		case <-ctx.Done():
			break
		}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"connectivity": items})
}

// localIPv4 returns the first non-loopback IPv4 address of this host.
func localIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, address := range addrs {
		ipNet, ok := address.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || ipNet.IP.To4() == nil {
			continue
		}
		ip := ipNet.IP.String()
		if ip == "127.0.0.1" || strings.HasPrefix(ip, "169.254.") {
			continue
		}
		return ip
	}
	return ""
}

// localIPv6 returns the first global (non-link-local, non-loopback, non-ULA)
// IPv6 address of this host, shown in the sidebar LAN line.
func localIPv6() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, address := range addrs {
		ipNet, ok := address.(*net.IPNet)
		if !ok || ipNet.IP.To4() != nil || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() {
			continue
		}
		ip := ipNet.IP.String()
		if strings.HasPrefix(ip, "fe80:") || strings.HasPrefix(ip, "fc") || strings.HasPrefix(ip, "fd") {
			continue
		}
		return ip
	}
	return ""
}

// probePublicIP asks public IP echo services in parallel (FlClash checkIp
// behaviour) and returns the first successful address plus country info.
// The local mixed-port (proxy exit) is the ONLY acceptable answer while it is
// reachable: the host's direct path is a mainland line (and often completes
// faster / returns an IPv6 CN address), so it must never stand in for the
// proxy exit.
func probePublicIP(ctx context.Context) (ip, country, countryCode string) {
	if transport := proxyTransport(); transport != nil {
		return probeOnce(ctx, transport)
	}
	return probeOnce(ctx, nil)
}

// probeOnce asks the echo sources in parallel through one transport and
// returns the first successful address.
func probeOnce(ctx context.Context, transport http.RoundTripper) (ip, country, countryCode string) {
	type source struct {
		url     string
		parseIP func(map[string]any) (string, string, string)
	}
	sources := []source{
		{"https://api.ipify.org?format=json", func(m map[string]any) (string, string, string) {
			return str(m["ip"]), "", ""
		}},
		{"https://ifconfig.co/json", func(m map[string]any) (string, string, string) {
			// ifconfig.co 的 ISO 代码字段是 country_iso（不是 country_code）
			return str(m["ip"]), str(m["country"]), str(m["country_iso"])
		}},
		{"https://ipinfo.io/json", func(m map[string]any) (string, string, string) {
			// ipinfo.io 的 country 字段本身就是两位 ISO 代码
			return str(m["ip"]), "", upper2(str(m["country"]))
		}},
	}
	type outcome struct {
		ip, country, code string
	}
	results := make(chan outcome, len(sources))
	// 代理出站对慢节点可能 5-6s 才返回响应头；放宽到 10s，避免误回退
	client := &http.Client{Timeout: 10 * time.Second}
	if transport != nil {
		client.Transport = transport
	}
	for _, src := range sources {
		src := src
		go func() {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.url, nil)
			if err != nil {
				results <- outcome{}
				return
			}
			req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; RouterLFExp/1.0)")
			resp, err := client.Do(req)
			if err != nil {
				results <- outcome{}
				return
			}
			var payload map[string]any
			readErr := json.NewDecoder(resp.Body).Decode(&payload)
			_ = resp.Body.Close()
			if readErr != nil {
				results <- outcome{}
				return
			}
			candidate, c, cc := src.parseIP(payload)
			results <- outcome{ip: candidate, country: c, code: cc}
		}()
	}
	var bestIP, bestGeo outcome
loop:
	for range sources {
		select {
		case r := <-results:
			if bestIP.ip == "" && r.ip != "" {
				bestIP = r
			}
			// 优先返回带国家/地区码的结果，保证旗帜与名称正确；
			// 无码源（ipify）只作为 IP 兜底。
			if bestGeo.code == "" && r.code != "" {
				bestGeo = r
			}
		case <-ctx.Done():
			break loop
		}
	}
	if bestGeo.ip != "" {
		return bestGeo.ip, bestGeo.country, bestGeo.code
	}
	if bestIP.ip != "" {
		return bestIP.ip, bestIP.country, bestIP.code
	}
	return "", "", ""
}

// upper2 uppercases a two-letter ISO country code (nil-safe).
func upper2(value string) string {
	if len(value) != 2 {
		return ""
	}
	return strings.ToUpper(value)
}

func str(value any) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(strings.Trim(valueString(value), `"`))
}

// proxyTransport returns an HTTP transport that routes through the local
// Mihomo mixed-port when it is reachable, so IP detection follows the proxy
// exit. Tries 127.0.0.1 first, then the host LAN address (the listener is
// bound to the LAN IP, so a loopback-only check is not enough). Falls back
// to direct (host exit) when the proxy is not listening.
func proxyTransport() *http.Transport {
	port := strconv.Itoa(coreMixedPort)
	hosts := []string{"127.0.0.1", localIPv4()}
	for _, host := range hosts {
		if host == "" {
			continue
		}
		address := net.JoinHostPort(host, port)
		conn, err := net.DialTimeout("tcp", address, 500*time.Millisecond)
		if err != nil {
			continue
		}
		_ = conn.Close()
		// Keep the tunneled connection on HTTP/1.1: Go's default HTTP/2 over
		// the mixed-port CONNECT stalls against the LFExp core (headers never
		// arrive), while HTTP/1.1 completes and returns the proxy exit.
		return &http.Transport{
			Proxy:             http.ProxyURL(&url.URL{Scheme: "http", Host: address}),
			TLSClientConfig:   &tls.Config{NextProtos: []string{"http/1.1"}},
			TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{},
			ForceAttemptHTTP2: false,
		}
	}
	return nil
}

func valueString(value any) string {
	switch current := value.(type) {
	case string:
		return current
	case json.Number:
		return current.String()
	case float64:
		return strconv.FormatFloat(current, 'f', -1, 64)
	default:
		return ""
	}
}

// processRSSMB returns the current process resident set size in MiB.
func processRSSMB() float64 {
	return rssMB(strconv.Itoa(os.Getpid()))
}

// processCoreRSSMB returns the mihomo-lfexp core process RSS in MiB.
func processCoreRSSMB() float64 {
	entries, err := filepath.Glob("/proc/[0-9]*/comm")
	if err != nil {
		return 0
	}
	for _, commPath := range entries {
		data, err := os.ReadFile(commPath)
		if err != nil || string(data) != "mihomo-lfexp\n" {
			continue
		}
		pid := filepath.Base(filepath.Dir(commPath))
		if rss := rssMB(pid); rss > 0 {
			return rss
		}
	}
	return 0
}

func rssMB(pid string) float64 {
	data, err := os.ReadFile("/proc/" + pid + "/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if kb, err := strconv.ParseFloat(fields[1], 64); err == nil {
					return kb / 1024
				}
			}
		}
	}
	return 0
}

// systemMemMB returns used/total system memory in MiB from /proc/meminfo.
func systemMemMB() (usedMB, totalMB float64) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	kib := map[string]float64{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.TrimSuffix(fields[0], ":")
		switch key {
		case "MemTotal", "MemAvailable":
			if v, err := strconv.ParseFloat(fields[1], 64); err == nil {
				kib[key] = v
			}
		}
	}
	total := kib["MemTotal"]
	available := kib["MemAvailable"]
	if total > 0 {
		totalMB = total / 1024
		usedMB = (total - available) / 1024
	}
	return usedMB, totalMB
}
