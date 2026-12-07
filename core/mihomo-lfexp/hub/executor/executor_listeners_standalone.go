//go:build standalone

package executor

import (
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

// applyConfigListeners 仅在 standalone 构建（go build -tags standalone）下启用：
// 恢复上游 mihomo 在 ApplyConfig 中创建入站监听的行为。
//
// 背景：FlClash 官方内核把 ApplyConfig 里的 updateListeners/updateTun 注释掉了
// （较新的 FlClash-Alpha 分支已直接删除，updateListeners 沦为死代码），因为端口由
// FlClash App 自带的 Go 桥负责创建（App 仓库 core/common.go 的 updateListeners 会
// 调 PatchInboundListeners + ReCreateHTTP/Socks/Redir/TProxy/Mixed/ShadowSocks/
// Vmess/Tuic），内核若重复创建会与 App 桥抢 bind。
//
// 但 standalone 二进制（如 kernel-release 产物 mihomo-lfexp-*）没有 App 桥，
// 必须自己建端口，否则配置里的 mixed-port/port/socks-port 永远不会监听。
// 因此用构建标签区分，App 构建保持官方行为、standalone 构建恢复上游行为。
func applyConfigListeners(general *config.General, listeners map[string]C.InboundListener, force bool) {
	updateListeners(general, listeners, force)
	updateTun(general)
}
