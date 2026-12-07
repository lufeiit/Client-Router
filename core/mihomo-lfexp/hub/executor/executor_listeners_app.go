//go:build !standalone

package executor

import (
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

// applyConfigListeners 在 App 构建（默认，无 standalone 标签）下是空操作：
// 端口由 FlClash App 桥创建（App 仓库 core/common.go 的 updateListeners），
// 内核不重复 bind，保持 FlClash 官方内核行为。
//
// 详见 executor_listeners_standalone.go 的说明。
func applyConfigListeners(_ *config.General, _ map[string]C.InboundListener, _ bool) {}
