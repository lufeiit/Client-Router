package manager

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
)

// maxLocalHosts bounds the user-provided domain overrides so a typo or a
// pasted list cannot bloat the core configuration (each entry lands in the
// mihomo hosts trie, which is rebuilt on every config apply).
const maxLocalHosts = 128

// localHostNameRE accepts ordinary DNS names (single label allowed, so LAN
// names like "router" work) and the "*.example.com" wildcard form. Labels are
// 1-63 chars, alphanumeric with inner hyphens; case is normalized before the
// check.
var localHostNameRE = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// LocalHosts returns a copy of the configured domain → LAN address overrides.
func (m *Manager) LocalHosts() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.current.Runtime.LocalHosts) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(m.current.Runtime.LocalHosts))
	for domain, addr := range m.current.Runtime.LocalHosts {
		out[domain] = addr
	}
	return out
}

// SetLocalHosts validates, persists, and (when the core can accept a config)
// applies the domain overrides immediately. It never requires a core restart:
// applySavedLocked sends a fresh YAML over the private core socket, which
// reloads the DNS hosts table.
func (m *Manager) SetLocalHosts(ctx context.Context, hosts map[string]string) error {
	normalized, err := normalizeLocalHosts(hosts)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current.Runtime.LocalHosts = normalized
	if err := m.store.Save(m.current); err != nil {
		return err
	}
	// Not logged in (or no core yet): the setting is persisted and will be
	// picked up by the next login/refresh. Reporting a hard error here would be
	// misleading, so return success.
	if m.runtime.CoreSocket == "" || m.current.Auth.AuthData == "" {
		return nil
	}
	if err := m.applySavedLocked(ctx, ""); err != nil {
		return fmt.Errorf("manager: local hosts saved but applying them to the core failed: %w", err)
	}
	return nil
}

// normalizeLocalHosts trims/lowercases domains and canonicalizes addresses.
// Empty input clears the table (nil). Anything that does not look like a DNS
// name or an IP literal is rejected instead of being silently dropped: a typo
// would otherwise turn into a DNS answer that never matches.
func normalizeLocalHosts(hosts map[string]string) (map[string]string, error) {
	if len(hosts) == 0 {
		return nil, nil
	}
	if len(hosts) > maxLocalHosts {
		return nil, fmt.Errorf("manager: at most %d local host entries are allowed", maxLocalHosts)
	}
	out := make(map[string]string, len(hosts))
	for rawDomain, rawAddr := range hosts {
		domain := strings.ToLower(strings.TrimSpace(rawDomain))
		domain = strings.TrimSuffix(domain, ".")
		if domain == "" || len(domain) > 253 || !localHostNameRE.MatchString(domain) {
			return nil, fmt.Errorf("manager: invalid domain %q (use a DNS name such as router.lan or *.lan)", rawDomain)
		}
		addr := strings.TrimSpace(rawAddr)
		parsed := net.ParseIP(addr)
		if parsed == nil {
			return nil, fmt.Errorf("manager: invalid IP address for %q (use an IPv4/IPv6 literal such as 192.168.1.10)", domain)
		}
		out[domain] = parsed.String()
	}
	return out, nil
}
