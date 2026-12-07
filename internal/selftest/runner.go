// Package selftest 在路由端跑冒烟脚本（scripts/smoke-router.sh）并把过程与结果落盘。
//
// 为什么需要（跨端对比 #7）：路由是无人值守设备，出问题时人不在现场。iOS 有
// `Documents/lf-selftest.json` 触发 + 结果落 App Group；桌面同样用数据目录里的
// `lf-selftest.json`。路由这一侧统一成同一套约定：
// 约定的 dataDir 是专用子目录 <data-dir>/selftest（不污染 state/secret 等根级文件）：
//
//	触发：<dataDir>/lf-selftest.json（读完即删；也支持 HTTP API 触发）
//	进度：<dataDir>/selftest-state.json（状态/时间戳/退出码）
//	结果：<dataDir>/selftest-result.json（最终状态 + 退出码）
//	日志：<dataDir>/selftest.log（逐行输出，供 tail）
//
// 文件命名与落盘方式刻意对齐 internal/updater（那里已有 update-state.json /
// update-result.json / update.log 的先例），运维与 CI 可以用同一套方式取回。
package selftest

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// StateFile/ResultFile/LogFile 落在数据目录里（与 updater 同惯例）。
	StateFile  = "selftest-state.json"
	ResultFile = "selftest-result.json"
	LogFile    = "selftest.log"
	// TriggerFile 是无人值守触发文件（与 iOS/桌面同名同约定：读完即删）。
	TriggerFile = "lf-selftest.json"

	maxTailLines   = 500
	triggerPollInt = 5 * time.Second
	defaultTimeout = 20 * time.Minute
)

// 状态取值（与 updater 的风格一致：idle / running / done / failed）。
const (
	StatusIdle    = "idle"
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"
)

var (
	// ErrBusy 表示上一次自测还没结束，拒绝并发执行。
	ErrBusy = errors.New("selftest_busy")
	// ErrLevelInvalid 表示 --level 不是 P0/P1/P2。
	ErrLevelInvalid = errors.New("selftest_level_invalid")
	// ErrHostRequired 表示 P1/P2 缺少 --host。
	ErrHostRequired = errors.New("selftest_host_required")
	// ErrCredentialsRequired 表示 P2 缺少账号密码。
	ErrCredentialsRequired = errors.New("selftest_credentials_required")
)

// Options 是一次自测的输入（触发文件 / API 请求体同构）。
type Options struct {
	Level      string `json:"level"`
	Host       string `json:"host,omitempty"`
	Port       int    `json:"port,omitempty"`
	Brand      string `json:"brand,omitempty"`
	Email      string `json:"email,omitempty"`
	Password   string `json:"password,omitempty"`
	Private    bool   `json:"private,omitempty"`
	ExpectCode string `json:"expect_code,omitempty"`
}

// Normalize 归一化默认值（level 缺省 P1；port 缺省 9090）。
func (o Options) Normalize() Options {
	out := o
	out.Level = strings.ToUpper(strings.TrimSpace(out.Level))
	if out.Level == "" {
		out.Level = "P1"
	}
	out.Host = strings.TrimSpace(out.Host)
	out.Brand = strings.TrimSpace(out.Brand)
	out.Email = strings.TrimSpace(out.Email)
	out.ExpectCode = strings.TrimSpace(out.ExpectCode)
	if out.Port == 0 {
		out.Port = 9090
	}
	return out
}

// Validate 校验参数（在校验期就拒绝，避免白白起一个必然失败的子进程）。
func (o Options) Validate() error {
	switch o.Level {
	case "P0", "P1", "P2":
	default:
		return ErrLevelInvalid
	}
	if o.Level != "P0" && o.Host == "" {
		return ErrHostRequired
	}
	if o.Level == "P2" && (o.Email == "" || o.Password == "") {
		return ErrCredentialsRequired
	}
	return nil
}

// State 是进度文档（不含密码）。
type State struct {
	Status     string   `json:"status"`
	Level      string   `json:"level,omitempty"`
	Trigger    string   `json:"trigger,omitempty"`
	Command    string   `json:"command,omitempty"`
	StartedAt  string   `json:"started_at,omitempty"`
	FinishedAt string   `json:"finished_at,omitempty"`
	ExitCode   *int     `json:"exit_code,omitempty"`
	Lines      []string `json:"lines"`
}

// Result 是最终结果（与 updater 的 result 文档同构）。
type Result struct {
	Status     string `json:"status"`
	Level      string `json:"level,omitempty"`
	ExitCode   int    `json:"exit_code"`
	FinishedAt string `json:"finished_at"`
}

// Runner 执行冒烟脚本并把过程落盘。
type Runner struct {
	mu         sync.Mutex
	dataDir    string
	scriptPath string
	timeout    time.Duration
	shell      string

	statePath  string
	resultPath string
	logPath    string

	running bool
	lines   []string
	started time.Time
	opts    Options
	trigger string
	// commandLine 是本次自测的命令行（已脱敏），供 Progress 在运行中与终态里展示。
	commandLine string
	cancel      context.CancelFunc
}

// NewRunner 创建执行器。dataDir 是受保护的状态目录，scriptPath 是 smoke-router.sh
// 的绝对路径。
func NewRunner(dataDir, scriptPath string) *Runner {
	return &Runner{
		dataDir:    dataDir,
		scriptPath: scriptPath,
		timeout:    defaultTimeout,
		shell:      "/bin/sh",
		statePath:  filepath.Join(dataDir, StateFile),
		resultPath: filepath.Join(dataDir, ResultFile),
		logPath:    filepath.Join(dataDir, LogFile),
	}
}

// SetTimeout 覆盖单次自测超时（测试用）。
func (r *Runner) SetTimeout(d time.Duration) { r.timeout = d }

// Running 返回是否正在跑。
func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// Start 后台执行一次自测（立即返回，进度用 Progress() 查）。
// trigger 只用于记录来源（"api" / "file"）。
func (r *Runner) Start(ctx context.Context, opts Options, trigger string) error {
	opts = opts.Normalize()
	if err := opts.Validate(); err != nil {
		return err
	}
	// 命令在加锁前算好（纯函数），锁内只做状态变更与落盘。
	args, env := r.command(opts)
	commandLine := r.shell + " " + strings.Join(maskArgs(args), " ")
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return ErrBusy
	}
	if err := os.MkdirAll(r.dataDir, 0o700); err != nil {
		r.mu.Unlock()
		return err
	}
	// 结果文件属于「上一次自测」：本次开始前先清掉，避免读到旧结果。
	_ = os.Remove(r.resultPath)
	r.resetLogLocked()
	r.running = true
	r.lines = nil
	r.opts = opts
	r.trigger = trigger
	r.started = time.Now()
	r.commandLine = commandLine

	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.timeout)
	r.cancel = cancel
	doc := &State{
		Status:    StatusRunning,
		Level:     opts.Level,
		Trigger:   trigger,
		Command:   r.commandLine,
		StartedAt: stamp(r.started),
	}
	r.writeStateLocked(doc)
	r.mu.Unlock()

	r.appendLine("开始自测：level=%s trigger=%s", opts.Level, trigger)
	go r.run(runCtx, args, env)
	return nil
}

// run 执行子进程并把输出逐行落盘。
func (r *Runner) run(ctx context.Context, args, env []string) {
	cmd := exec.CommandContext(ctx, r.shell, args...)
	cmd.Env = env
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		r.finish(StatusFailed, -1, "无法获取子进程输出：%v", err)
		return
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		r.finish(StatusFailed, -1, "无法启动冒烟脚本：%v", err)
		return
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		r.appendLine("%s", scanner.Text())
	}
	waitErr := cmd.Wait()
	if waitErr != nil && ctx.Err() != nil {
		r.finish(StatusFailed, -1, "自测超时（%s）已被终止", r.timeout)
		return
	}
	code := 0
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		code = exitErr.ExitCode()
	} else if waitErr != nil {
		r.finish(StatusFailed, -1, "自测进程异常：%v", waitErr)
		return
	}
	status := StatusDone
	if code != 0 {
		status = StatusFailed
	}
	r.finish(status, code, "自测结束：status=%s exit=%d", status, code)
}

// finish 写结果与终态。
func (r *Runner) finish(status string, code int, format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = false
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	r.appendLineLocked(format, args...)
	finished := stamp(time.Now())
	exit := code
	doc := &State{
		Status:     status,
		Level:      r.opts.Level,
		Trigger:    r.trigger,
		Command:    r.commandLine,
		StartedAt:  stamp(r.started),
		FinishedAt: finished,
		ExitCode:   &exit,
		Lines:      append([]string(nil), r.lines...),
	}
	r.writeStateLocked(doc)
	// 结果文件单独一份：服务重启后前端/CI 只靠它就知道「上一次到底成没成」。
	if err := writeJSONFile(r.resultPath, &Result{
		Status:     status,
		Level:      r.opts.Level,
		ExitCode:   code,
		FinishedAt: finished,
	}); err != nil {
		r.appendLineLocked("写结果文件失败：%v", err)
	}
}

// Progress 返回最近一次自测的状态与输出尾部。
func (r *Runner) Progress() State {
	r.mu.Lock()
	if r.running {
		lines := append([]string(nil), r.lines...)
		exit := -1
		doc := State{
			Status:    StatusRunning,
			Level:     r.opts.Level,
			Trigger:   r.trigger,
			Command:   r.commandLine,
			StartedAt: stamp(r.started),
			ExitCode:  &exit,
			Lines:     tail(lines, maxTailLines),
		}
		r.mu.Unlock()
		return doc
	}
	r.mu.Unlock()

	var doc State
	if data, err := os.ReadFile(r.statePath); err == nil {
		_ = json.Unmarshal(data, &doc)
	}
	if doc.Status == "" {
		doc.Status = StatusIdle
	}
	if lines := r.readLogTail(); len(lines) > 0 {
		doc.Lines = lines
	}
	return doc
}

// Result 返回最终结果（不存在时 Status=idle）。
func (r *Runner) Result() Result {
	var out Result
	if data, err := os.ReadFile(r.resultPath); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	if out.Status == "" {
		out.Status = StatusIdle
	}
	return out
}

// Watch 轮询触发文件（读完即删），发现就按文件里的参数跑一次。ctx 结束时退出。
func (r *Runner) Watch(ctx context.Context) {
	ticker := time.NewTicker(triggerPollInt)
	defer ticker.Stop()
	for {
		r.checkTrigger(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// checkTrigger 是 Watch 的单次检查（导出给测试用）。
func (r *Runner) CheckTrigger(ctx context.Context) { r.checkTrigger(ctx) }

func (r *Runner) checkTrigger(ctx context.Context) {
	path := filepath.Join(r.dataDir, TriggerFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	// 读完即删（与 iOS 一致）：否则会反复触发。
	_ = os.Remove(path)
	var opts Options
	if err := json.Unmarshal(data, &opts); err != nil {
		r.appendLine("触发文件内容非法，已忽略：%v", err)
		return
	}
	// 触发文件里的密码通过环境变量传给脚本，避免出现在进程命令行里（ps 可见）。
	if err := r.Start(ctx, opts, "file"); err != nil {
		r.appendLine("触发文件自测未启动：%v", err)
	}
}

// command 组装脚本参数与子进程环境。
//
// 密码走环境变量（SMOKE_PASSWORD）而不是 --password：命令行参数在 ps 下可见。
func (r *Runner) command(opts Options) ([]string, []string) {
	args := []string{r.scriptPath, "--level", opts.Level}
	if opts.Host != "" {
		args = append(args, "--host", opts.Host)
	}
	if opts.Port != 0 {
		args = append(args, "--port", fmt.Sprint(opts.Port))
	}
	if opts.Brand != "" {
		args = append(args, "--brand", opts.Brand)
	}
	if opts.Email != "" {
		args = append(args, "--email", opts.Email)
	}
	if opts.Private {
		args = append(args, "--private")
	}
	if opts.ExpectCode != "" {
		args = append(args, "--expect-code", opts.ExpectCode)
	}
	env := append(os.Environ(), "SMOKE_PASSWORD="+opts.Password)
	return args, env
}

func (r *Runner) appendLine(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.appendLineLocked(format, args...)
}

func (r *Runner) appendLineLocked(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	r.lines = append(r.lines, line)
	if len(r.lines) > maxTailLines*2 {
		r.lines = r.lines[len(r.lines)-maxTailLines:]
	}
	f, err := os.OpenFile(r.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		_, _ = fmt.Fprintf(f, "%s %s\n", stamp(time.Now()), line)
		_ = f.Close()
	}
}

func (r *Runner) resetLogLocked() {
	_ = os.Remove(r.logPath)
}

func (r *Runner) writeStateLocked(doc *State) {
	if doc.Lines == nil {
		doc.Lines = append([]string(nil), r.lines...)
	}
	if err := writeJSONFile(r.statePath, doc); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "selftest: write state: %v\n", err)
	}
}

// readLogTail 读日志尾部（服务重启后仍能看到上一次的输出）。
func (r *Runner) readLogTail() []string {
	data, err := os.ReadFile(r.logPath)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	return tail(lines, maxTailLines)
}

func tail(lines []string, n int) []string {
	if len(lines) <= n {
		return lines
	}
	return lines[len(lines)-n:]
}

// maskArgs 生成可安全记录的命令行描述（密码从不出现在参数里，这里只是兜底）。
func maskArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		out = append(out, args[i])
		if args[i] == "--password" && i+1 < len(args) {
			out = append(out, "***")
			i++
		}
	}
	return out
}

func writeJSONFile(path string, payload any) error {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func stamp(t time.Time) string { return t.Format(time.RFC3339) }
