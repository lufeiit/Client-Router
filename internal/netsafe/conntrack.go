// Package netsafe 提供网络自愈守护：内核 conntrack 连接跟踪表接近打满时，
// 自动扩容上限、缩短老化时间，并在必要时清空连接跟踪表。
//
// 背景（2026-09-11 线上故障）：旁路由（tproxy + 内网全量流量）会大量占用
// conntrack。当上游光猫/网关重启时，大批连接失效并在短时间内疯狂重试，
// 很容易冲爆默认上限（内存小的机器内核按内存推算，实测仅 5632）。表满后
// 内核直接丢弃所有新连接（dmesg: nf_conntrack: table full, dropping packet），
// 表现为"局域网所有设备断网、节点测速全部失败、分流失效"，而且旧条目要等
// established 超时（默认 5 天）才会老化回收，**不会自愈**。
//
// 本守护不依赖任何外部防火墙脚本或 conntrack-tools：直接读 /proc 计数、
// 写 /proc 参数，并用 netlink 清表。
package netsafe

import (
	"context"
	"fmt"
	"log"
	"time"

	"router-lfexp/internal/safelog"
)

// 默认参数。
const (
	DefaultInterval   = 30 * time.Second // 检查间隔
	DefaultWarnRatio  = 0.80             // 扩容阈值（占用率）
	DefaultFlushRatio = 0.95             // 清表阈值（占用率）
	// DefaultMaxLimit 是扩容上限的**绝对天花板**（显式配置与按内存推导都不会
	// 超过它；读不到内存信息时的默认值也用它，保持与旧版一致）。
	DefaultMaxLimit = 1 << 20
	// minMaxLimit 是扩容上限的地板：再小的设备也要留出突发余量。
	minMaxLimit = 16384
	// bytesPerConnLimit 是「每多少内存允许一条 conntrack」，与启动脚本
	// ensure_conntrack_baseline 的基线口径保持一致（实际单条约 300B，其余留给
	// 哈希桶/结构开销与突发余量）。
	bytesPerConnLimit = 32 << 10
)

// maxLimitForMemory 按内存推导 nf_conntrack_max 的扩容上限（钳在
// [minMaxLimit, DefaultMaxLimit]）。
//
// 为什么不固定 1<<20：1GB 的机器上 100 万条最坏能吃掉几百 MB —— 小内存路由器
// 会被连接跟踪吃光内存（实测该机型只剩百兆级可用内存）。读不到内存信息时
// 保持旧行为（天花板），不凭猜测收紧。
func maxLimitForMemory(totalBytes int64) int {
	if totalBytes <= 0 {
		return DefaultMaxLimit
	}
	limit := int(totalBytes / bytesPerConnLimit)
	if limit < minMaxLimit {
		return minMaxLimit
	}
	if limit > DefaultMaxLimit {
		return DefaultMaxLimit
	}
	return limit
}

// Options 控制守护行为，零值使用默认。
type Options struct {
	Interval   time.Duration // 检查间隔
	WarnRatio  float64       // 达到该占用率开始扩容
	FlushRatio float64       // 达到该占用率主动清表
	MaxLimit   int           // nf_conntrack_max 扩容上限
	Report     func(string)  // 记录动作的回调（nil 时写默认 logger）
}

func (o *Options) normalize() {
	if o.Interval <= 0 {
		o.Interval = DefaultInterval
	}
	if o.WarnRatio <= 0 || o.WarnRatio >= 1 {
		o.WarnRatio = DefaultWarnRatio
	}
	if o.FlushRatio <= 0 || o.FlushRatio >= 1 {
		o.FlushRatio = DefaultFlushRatio
	}
	if o.MaxLimit <= 0 {
		o.MaxLimit = maxLimitForMemory(memoryTotalBytes())
	}
	if o.Report == nil {
		o.Report = func(msg string) { log.Printf("netsafe: %s", safelog.Redact(msg)) }
	}
}

// Start 启动 conntrack 守护：立即检查一次，之后按 Interval 周期检查。
// ctx 取消后守护退出。不支持的平台（非 Linux / 未启用 conntrack）静默空转。
func Start(ctx context.Context, opts Options) {
	opts.normalize()
	go func() {
		checkOnce(&opts)
		ticker := time.NewTicker(opts.Interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				checkOnce(&opts)
			}
		}
	}()
}

// checkOnce 检查一次占用率并按需处理。
func checkOnce(opts *Options) {
	count, max, err := readCounters()
	if err != nil || max <= 0 {
		return // 平台不支持或 conntrack 未启用
	}
	ratio := float64(count) / float64(max)
	if ratio < opts.WarnRatio {
		return
	}

	// 1) 先扩容：上限翻倍（带上限保护），给突发流量留空间。
	if max < opts.MaxLimit {
		next := max * 2
		if next > opts.MaxLimit {
			next = opts.MaxLimit
		}
		if err := setLimit(next); err == nil {
			opts.Report(fmt.Sprintf("conntrack 占用 %.0f%%（%d/%d），上限提升至 %d",
				ratio*100, count, max, next))
			max = next
		} else {
			opts.Report(fmt.Sprintf("conntrack 占用 %.0f%%（%d/%d），提升上限失败: %v",
				ratio*100, count, max, err))
		}
	}

	// 2) 缩短老化时间，加速失效连接自然回收（幂等写，失败忽略）。
	shortenTimeouts()

	// 3) 仍逼近打满 → 主动清表（会短暂中断已建立连接，是必要的恢复代价）。
	if float64(count)/float64(max) >= opts.FlushRatio {
		if err := flush(); err != nil {
			opts.Report(fmt.Sprintf("conntrack 占用 %.0f%%（%d/%d），清表失败: %v",
				ratio*100, count, max, err))
			return
		}
		opts.Report(fmt.Sprintf("conntrack 占用 %.0f%%（%d/%d），已清空连接跟踪表",
			ratio*100, count, max))
	}
}
