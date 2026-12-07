//go:build !with_low_memory

package net

import (
	"io"

	"github.com/metacubex/sing/common/bufio"
)

// relayCopy 默认路径：sing 原始复制（与上游一致）。
// 移植自 TokenPLS/Hako（GPL-3.0）common/net/relay_copy_standard.go。
func relayCopy(destination io.Writer, source io.Reader) (int64, error) {
	return bufio.Copy(destination, source)
}
