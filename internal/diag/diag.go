// Package diag 实现「面板驱动的诊断日志上报」，口径与桌面 FlClash 的
// lib/core/diag_report_flag.dart 一致。
//
// 为什么路由端比桌面更需要：路由是用户摸不到的设备，出问题时用户只能描述
// 「网不能用了」，客服拿不到任何现场。桌面至少还能让用户导出日志。
//
// 开关来源（三层，与桌面同序）：
//  1. 面板账号级 `diag_report`，随 /user/getSubscribe 下发；
//  2. 用户显式开启 → 7 天租约（CollectLease）；
//  3. 面板还没答复时 → 30 分钟引导窗口（BootstrapWindow），只够抓一次登录/订阅失败。
//
// 安全边界（与桌面一致）：
//   - 开关**只在内存**，不落盘（state.enc 也不存），进程重启回到关闭；
//   - 上报内容一律先打码，且**二次打码**（见 StrictMask）；
//   - 上报静默：不弹窗、不影响连接。
package diag

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"router-lfexp/internal/safelog"
)

const (
	// CollectLease 用户显式开启后的采集租约。
	CollectLease = 7 * 24 * time.Hour
	// BootstrapWindow 面板尚未答复时的引导窗口（只够抓一次失败现场）。
	BootstrapWindow = 30 * time.Minute
	// MaxPayload 明文上限：gzip 后要能压进面板的 2MB 限制。
	MaxPayload = 4 << 20
)

// Policy 是采集开关的内存状态。
type Policy struct {
	mu            sync.Mutex
	user          bool
	until         time.Time
	panelAnswered bool
	firstSeen     time.Time
}

var policy = &Policy{firstSeen: time.Now()}

// Apply 应用面板下发的开关值（每次 getSubscribe 都会带）。
func Apply(panelValue bool) { policy.Apply(panelValue) }

// Active 报告当前是否处于采集期。
func Active() bool { return policy.Active() }

// Reason 返回采集原因（user / bootstrap / none），用于日志。
func Reason() string { return policy.Reason() }

func (p *Policy) Apply(panelValue bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.user = panelValue
	p.panelAnswered = true
	if panelValue {
		p.until = time.Now().Add(CollectLease)
	} else {
		p.until = time.Time{}
	}
}

func (p *Policy) Active() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.user {
		return !p.until.IsZero() && time.Now().Before(p.until)
	}
	if p.panelAnswered {
		return false
	}
	return time.Since(p.firstSeen) < BootstrapWindow
}

func (p *Policy) Reason() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.user && !p.until.IsZero() && time.Now().Before(p.until) {
		return "user"
	}
	if !p.panelAnswered && time.Since(p.firstSeen) < BootstrapWindow {
		return "bootstrap"
	}
	return "none"
}

// Collector 是进程日志的环形缓冲（只存已经过 safelog 打码的行）。
type Collector struct {
	mu    sync.Mutex
	lines []string
	max   int
}

// NewCollector 建一个最多保留 max 行的收集器。
func NewCollector(max int) *Collector {
	if max <= 0 {
		max = 400
	}
	return &Collector{max: max}
}

// Write 实现 io.Writer，方便直接挂到 log.SetOutput。
func (c *Collector) Write(p []byte) (int, error) {
	c.Add(string(p))
	return len(p), nil
}

// Add 追加一行（自动裁掉超出部分）。
func (c *Collector) Add(line string) {
	line = strings.TrimRight(line, "\n")
	if strings.TrimSpace(line) == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, line)
	if len(c.lines) > c.max {
		c.lines = c.lines[len(c.lines)-c.max:]
	}
}

// Snapshot 取一份副本。
func (c *Collector) Snapshot() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.lines))
	copy(out, c.lines)
	return out
}

// Payload 组装好的上报体。
type Payload struct {
	// Data = base64(gzip(明文))，POST 的 data 字段。
	Data string
	// SHA = **明文**（不是 gzip 之后）的 sha256 小写十六进制。
	SHA string
	// Raw 明文行数，便于日志。
	Lines int
}

// Build 把若干行日志组装成上报体。
//
// mask 必须是「二次打码」：路由的 safelog 有意保留局域网地址（排障要看是哪台
// 内网设备），但上报出去的东西不该带 —— 这里再过一遍严格掩码。
func Build(header string, lines []string) (Payload, error) {
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("\n")
	for _, line := range lines {
		b.WriteString(StrictMask(line))
		b.WriteString("\n")
		if b.Len() > MaxPayload {
			break
		}
	}
	plain := b.String()

	sum := sha256.Sum256([]byte(plain))

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write([]byte(plain)); err != nil {
		_ = zw.Close()
		return Payload{}, err
	}
	if err := zw.Close(); err != nil {
		return Payload{}, err
	}

	return Payload{
		Data:  base64.StdEncoding.EncodeToString(gz.Bytes()),
		SHA:   hex.EncodeToString(sum[:]),
		Lines: len(lines),
	}, nil
}

// ── 二次打码 ─────────────────────────────────────────────────────────

var (
	strictCredRe   = regexp.MustCompile(`(?i)(auth-key|reality-key|uuid|password|token|secret)\s*[:=]\s*[^\s,;]+`)
	strictV4Re     = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}(?::\d{1,5})?\b`)
	strictV6Re     = regexp.MustCompile(`\[[0-9a-fA-F:.]+\](?::\d{1,5})?`)
	strictV6BareRe = regexp.MustCompile(`(?:[0-9a-fA-F]{1,4}:){3,}(?::?[0-9a-fA-F]{1,4})?`)
)

// StrictMask 是**上报前的第二道掩码**。
//
// 路由的 safelog.MaskIPs 有意保留局域网/私网地址（排障要看是哪台内网设备，
// 用户 2026-09-19 明确）—— 这条对本地面板是对的，但日志一旦上报出去，
// 内网拓扑就成了外部数据。所以上报前再过一遍：**所有** IP（含私网、回环）
// 一律打掉，凭据字段再兜一次。
func StrictMask(line string) string {
	line = safelog.MaskIPs(line) // 公网 IP / 端口 / 已登记 API 域名 / 凭据
	line = strictCredRe.ReplaceAllString(line, "$1=***")
	line = strictV6Re.ReplaceAllString(line, "[v6]***")
	line = strictV6BareRe.ReplaceAllString(line, "v6:***")
	line = strictV4Re.ReplaceAllString(line, "***.***.***.***")
	return line
}

// defaultCollector 是进程级默认收集器。
//
// 用包级单例而不是层层传参：main 创建 logger 时要挂它，serveCoreProcess 里
// 起调度时要用它，中间隔着 20 多个参数 —— 传进去只会让签名更难读。
var defaultCollector = NewCollector(400)

// DefaultCollector 返回进程级收集器（挂到 logger 输出、上报时取快照都用它）。
func DefaultCollector() *Collector { return defaultCollector }

// ── 触发与调度 ───────────────────────────────────────────────────────

// triggerCh 是「尽快报一次」的信号（缓冲 1，重复请求自动合并）。
var triggerCh = make(chan struct{}, 1)

// Trigger 请求尽快上报一次（非阻塞）。
//
// 用在「故障现场」：订阅刷新失败、登录失败这类时刻，等定时器就错过现场了。
// 桌面端也是这么做的（失败即抓一次）。
func Trigger() {
	select {
	case triggerCh <- struct{}{}:
	default:
	}
}

// Start 起后台调度：定时 + 触发，活跃才真正上报。
//
// 退避：失败后间隔翻倍，封顶 30 分钟 —— 面板对 logReport 有限流，
// 网络不通时更不该每 10 分钟打一次空转（桌面早期就吃过这个亏）。
func Start(ctx context.Context, interval time.Duration, upload func(context.Context) error) {
	if interval <= 0 {
		interval = 10 * time.Minute
	}
	go func() {
		backoff := time.Duration(0)
		timer := time.NewTimer(interval)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-triggerCh:
			case <-timer.C:
			}
			if Active() {
				if err := upload(ctx); err != nil {
					if backoff == 0 {
						backoff = interval
					} else {
						backoff *= 2
					}
					if backoff > 30*time.Minute {
						backoff = 30 * time.Minute
					}
					log.Printf("[diag] 上报失败（下次间隔 %s）：%v", interval+backoff, err)
				} else {
					backoff = 0
				}
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(interval + backoff)
		}
	}()
}
