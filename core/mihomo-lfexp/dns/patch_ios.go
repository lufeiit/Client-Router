//go:build ios

package dns

import (
	"github.com/metacubex/mihomo/component/resolver"
)

// FlushCacheWithDefaultResolver 与 patch_android.go 行为一致。
func FlushCacheWithDefaultResolver() {
	resolver.ClearCache()
	resolver.ResetConnection()
}

// UpdateSystemDNS: iOS 无法修改系统 DNS（由 NetworkExtension 的
// NEPacketTunnelNetworkSettings 配置），此处仅重置内部系统解析器。
func UpdateSystemDNS(addr []string) {
	resolver.ClearCache()
	resolver.ResetConnection()
}
