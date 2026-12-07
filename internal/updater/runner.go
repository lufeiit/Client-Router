package updater

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// 一键更新：安装地址不固定 —— 浏览器/面板可以传任意镜像站地址（镜像经常
// 增减、换域名，所以脚本与客户端都不内置网址）。安装脚本就是给客户安装
// 节点用的普通 shell 脚本，客户端不做签名/加密校验（恢复以前的形式）；
// 「不想让别人用」的管控在面板侧 —— 换设备组 key 后面板即拒绝节点连接。
// 待面板与升级地址迁移 https 后打开 REQUIRE_HTTPS 开关即可强制加密传输。
//
// 为什么进度要落盘：安装脚本的最后一步通常是「重启本服务」，而本进程就是被重启
// 的那一个 —— 内存里的进度会随之消失。所以进度写在 dataDir 下，重启后仍可读取，
// 前端「安装进度」弹窗据此显示最终结果与完整输出。
const (
	maxUpdateScriptSize = 4 << 20
	updateTimeout       = 30 * time.Minute
	updateTailBytes     = 192 << 10
	updateTailLines     = 500
	updateStateFile     = "update-state.json"
	updateResultFile    = "update-result.json"
	updateLogFile       = "update.log"
	updateUnitPrefix    = "router-lfexp-update-"
	// updateScriptPrefix 是写在数据目录里的临时脚本/包装器文件名前缀；包装器跑完
	// 会自己删掉它们。
	updateScriptPrefix = "update-script-"
	updateShell        = "/bin/sh"
)

// 更新状态。running 由本进程写入；done/failed 由脱离本服务运行的包装脚本写入。
const (
	UpdateIdle    = "idle"
	UpdateRunning = "running"
	UpdateDone    = "done"
	UpdateFailed  = "failed"
)

var (
	// ErrUpdateBusy 表示上一次更新还没结束（或未确认结束），拒绝并发执行。
	ErrUpdateBusy = errors.New("update_busy")
	// ErrUpdateURLMissing 表示没有提供安装脚本地址。
	ErrUpdateURLMissing = errors.New("update_url_missing")
	// ErrUpdateURLInvalid 表示地址不是 http/https 的合法 URL。
	ErrUpdateURLInvalid = errors.New("update_url_invalid")
)

var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")

// Progress 是「安装进度」弹窗的数据来源。
type Progress struct {
	Status     string   `json:"status"`
	Running    bool     `json:"running"`
	Script     string   `json:"script,omitempty"`
	StartedAt  string   `json:"started_at,omitempty"`
	FinishedAt string   `json:"finished_at,omitempty"`
	ExitCode   *int     `json:"exit_code,omitempty"`
	Lines      []string `json:"lines"`
}

// updateDoc 由本进程写入，用于记录本次更新的上下文（脚本地址、更新前的版本目录）。
type updateDoc struct {
	Status    string `json:"status"`
	Script    string `json:"script,omitempty"`
	Previous  string `json:"previous,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
}

// updateResult 由包装脚本写入：安装脚本退出码与结束状态。服务被重启后，前端
// 只能靠它得知「上一次更新到底成功没有」。
type updateResult struct {
	Status     string `json:"status"`
	ExitCode   int    `json:"exit_code"`
	FinishedAt string `json:"finished_at"`
}

// Runner 执行安装脚本，并把过程输出持久化。
type Runner struct {
	mu         sync.Mutex
	client     *http.Client
	prefix     string
	dataDir    string
	logPath    string
	statePath  string
	resultPath string
}

// NewRunner 创建更新执行器。prefix 是发布根目录（含 current 软链接），dataDir 是
// 受保护的状态目录（进度与日志落在这里，重启后可读）。
func NewRunner(prefix, dataDir string) *Runner {
	return &Runner{
		client:     &http.Client{Timeout: 60 * time.Second},
		prefix:     prefix,
		dataDir:    dataDir,
		logPath:    filepath.Join(dataDir, updateLogFile),
		statePath:  filepath.Join(dataDir, updateStateFile),
		resultPath: filepath.Join(dataDir, updateResultFile),
	}
}

// SetHTTPClient 替换脚本下载用的 HTTP 客户端（lfrouterd 注入带
// LF.PEM 私有 CA 的信任客户端；缺省保持系统根证书）。
func (r *Runner) SetHTTPClient(client *http.Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if client != nil {
		r.client = client
	}
}

// Start 下载安装脚本并在后台执行。返回后更新才开始，进度通过 Progress() 查询。
func (r *Runner) Start(ctx context.Context, scriptURL string) error {
	trimmed := strings.TrimSpace(scriptURL)
	if trimmed == "" {
		return ErrUpdateURLMissing
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ErrUpdateURLInvalid
	}
	if requireHTTPS.Load() && parsed.Scheme != "https" {
		return ErrHTTPSRequired
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// 注意用 Running() 而不是状态文件里的 status：上一次更新成功后状态文件仍然写着
	// running（完成状态记在结果文件里），只看 status 会把上一次的更新当成正在跑。
	if r.Running() {
		return ErrUpdateBusy
	}
	content, err := download(ctx, r.client, trimmed, maxUpdateScriptSize)
	if err != nil {
		// 下载失败也要留下痕迹，用户反馈时报错信息才完整。
		r.resetLog()
		r.appendLine("下载安装脚本失败：%s", trimmed)
		r.appendLine("%v", err)
		r.writeDoc(&updateDoc{Status: UpdateFailed, Script: trimmed, StartedAt: stamp(time.Now())})
		return err
	}
	if err := validateScript(content); err != nil {
		r.resetLog()
		r.appendLine("安装脚本内容不合法：%s", trimmed)
		r.appendLine("%v", err)
		r.writeDoc(&updateDoc{Status: UpdateFailed, Script: trimmed, StartedAt: stamp(time.Now())})
		return err
	}
	if err := os.MkdirAll(r.dataDir, 0o700); err != nil {
		return err
	}
	// 脚本与包装器必须写在受保护的数据目录里，不能放 /tmp：router-lfexp 以
	// PrivateTmp 运行时，服务看到的 /tmp 是私有命名空间，而包装器由 systemd
	// 在系统命名空间里启动，读不到那些文件（实测报 "cannot open ... wrapper.sh"）。
	scriptPath := filepath.Join(r.dataDir, updateScriptPrefix+randomSuffix()+".sh")
	if err := os.WriteFile(scriptPath, content, 0o700); err != nil {
		return err
	}
	previous := r.currentTarget()
	wrapperPath := filepath.Join(r.dataDir, updateScriptPrefix+randomSuffix()+".wrapper.sh")
	if err := os.WriteFile(wrapperPath, []byte(r.wrapperScript(scriptPath, previous)), 0o700); err != nil {
		_ = os.Remove(scriptPath)
		return err
	}
	// 结果文件属于「上一次更新」，这一次开始前先清掉，避免读到旧结果。
	_ = os.Remove(r.resultPath)
	r.resetLog()
	r.appendLine("开始更新：%s", trimmed)
	if previous != "" {
		r.appendLine("更新前版本目录：%s", previous)
	} else {
		r.appendLine("未检测到 current 版本目录，按全新安装处理")
	}
	r.appendLine("安装脚本已下载（%d 字节），开始执行", len(content))
	started := time.Now()
	document := &updateDoc{
		Status:    UpdateRunning,
		Script:    trimmed,
		Previous:  previous,
		StartedAt: stamp(started),
		ExpiresAt: stamp(started.Add(updateTimeout)),
	}
	r.writeDoc(document)
	unit, err := startBackground(wrapperPath)
	if err != nil {
		r.appendLine("无法启动安装脚本：%v", err)
		failed := *document
		failed.Status = UpdateFailed
		r.writeDoc(&failed)
		return err
	}
	go r.watchStart(unit)
	return nil
}

// watchStart 盯一下包装器是否真的跑起来了。包装器由 systemd 在独立 unit 里启动，
// 启动本身可能失败（找不到解释器、权限、cgroup 问题），这时启动命令仍然返回成功，
// 但脚本一行也不会执行 —— 不处理的话界面上会一直显示「安装中」，直到超时才报错。
func (r *Runner) watchStart(unit string) {
	if unit == "" {
		return
	}
	time.Sleep(3 * time.Second)
	if r.resultReady() || !unitFailed(unit) {
		return
	}
	doc := r.readDoc()
	if doc == nil || doc.Status != UpdateRunning {
		return
	}
	r.appendLine("安装脚本未能启动（systemd unit %s 启动失败），请检查设备上的更新环境", unit)
	failed := *doc
	failed.Status = UpdateFailed
	r.writeDoc(&failed)
}

// Progress 返回最近一次更新的状态与输出尾部。它只读文件，因此服务被安装脚本
// 重启之后依然能给出正确结果。
func (r *Runner) Progress() Progress {
	doc := r.readDoc()
	progress := Progress{Status: UpdateIdle, Lines: r.tailLog()}
	if doc != nil {
		progress.Status = doc.Status
		progress.Script = doc.Script
		progress.StartedAt = doc.StartedAt
	}
	if progress.Status == UpdateRunning {
		switch {
		case r.resultReady():
			result := r.readResult()
			progress.Status = result.Status
			progress.ExitCode = &result.ExitCode
			progress.FinishedAt = result.FinishedAt
		case expired(doc.ExpiresAt):
			// 脚本把服务重启后没能写回结果（或干脆卡死）：按中断处理，避免界面
			// 永远停在「安装中」。
			progress.Status = UpdateFailed
		}
	}
	progress.Running = progress.Status == UpdateRunning
	return progress
}

// Running 是 Progress 的轻量版：只看状态文件，不读日志，供接口高频轮询使用。
func (r *Runner) Running() bool {
	doc := r.readDoc()
	if doc == nil || doc.Status != UpdateRunning {
		return false
	}
	if r.resultReady() {
		return false
	}
	return !expired(doc.ExpiresAt)
}

// wrapperScript 生成包装脚本。安装脚本通常会重启 router-lfexp，届时本进程已被
// 替换，只有独立运行的包装器能把退出码写进结果文件。
func (r *Runner) wrapperScript(scriptPath, previous string) string {
	current := filepath.Join(r.prefix, "current")
	return fmt.Sprintf(`#!/bin/sh
# Router LFExp 更新包装器（由 lfrouterd 生成，仅本次更新使用）
LOG=%s
RESULT=%s
CURRENT=%s
log() { printf '[%%s] %%s\n' "$(date '+%%H:%%M:%%S')" "$1" >> "$LOG"; }
log "安装脚本开始执行：%s"
/bin/sh %s >> "$LOG" 2>&1
CODE=$?
log "安装脚本退出码 $CODE"
if [ "$CODE" -ne 0 ]; then
  # 只在「升级把 current 指向了一个并不存在的目录」时回滚：脚本可能只是最后一步
  # 失败，无条件回滚会把已经装好的新版本又切回旧的。
  NEW=$(readlink "$CURRENT" 2>/dev/null)
  PREVIOUS=%s
  ROOT=%s
  if [ -n "$PREVIOUS" ] && [ "$NEW" != "$PREVIOUS" ]; then
    case "$NEW" in
      /*) NEWABS="$NEW" ;;
      "") NEWABS="" ;;
      *) NEWABS="$ROOT/$NEW" ;;
    esac
    if [ -n "$NEWABS" ] && [ ! -d "$NEWABS" ] && [ -d "$PREVIOUS" ]; then
      ln -sfn "$PREVIOUS" "$CURRENT" && log "新版本目录不存在，已回滚到 $PREVIOUS"
    fi
  fi
fi
if [ "$CODE" -eq 0 ]; then STATUS=done; else STATUS=failed; fi
printf '{"status":"%%s","exit_code":%%s,"finished_at":"%%s"}' "$STATUS" "$CODE" "$(date '+%%Y-%%m-%%dT%%H:%%M:%%S%%z')" > "$RESULT"
rm -f %s "$0"
exit $CODE
`,
		shellQuote(r.logPath),
		shellQuote(r.resultPath),
		shellQuote(current),
		shellQuote(scriptPath),
		shellQuote(scriptPath),
		shellQuote(previous),
		shellQuote(r.prefix),
		shellQuote(scriptPath),
	)
}

// validateScript 只做最低限度的合法性检查：必须是有内容的文本脚本。这里只
// 拦截明显的非脚本内容（空文件/二进制），避免把二进制/HTML 当 shell 跑出
// 莫名其妙的报错。
func validateScript(content []byte) error {
	if len(content) == 0 {
		return errors.New("updater: update script is empty")
	}
	for _, current := range content {
		if current == 0 {
			return errors.New("updater: update script is not a text script")
		}
	}
	return nil
}

// startBackground 让安装脚本脱离本服务的进程/会话运行：脚本最后一步通常要重启
// router-lfexp，如果它还留在本服务的 cgroup 里，systemd 会连同它一起杀掉，安装
// 就会停在一半。systemd-run 提供独立 unit（优先，返回 unit 名供启动自检），没有
// systemd 的设备退回 setsid。
func startBackground(wrapperPath string) (string, error) {
	if path, err := exec.LookPath("systemd-run"); err == nil {
		unit := updateUnitPrefix + randomSuffix()
		command := exec.Command(path, "--quiet", "--collect", "--unit", unit,
			"--description", "Router LFExp update", updateShell, wrapperPath)
		command.Stdout, command.Stderr = io.Discard, io.Discard
		if err := command.Run(); err == nil {
			return unit, nil
		}
	}
	command := exec.Command(updateShell, wrapperPath)
	command.Stdin, command.Stdout, command.Stderr = nil, io.Discard, io.Discard
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return "", fmt.Errorf("updater: start update script: %w", err)
	}
	go func() { _ = command.Wait() }()
	return "", nil
}

// unitFailed 判断 systemd unit 是否已经进入 failed 状态。
func unitFailed(unit string) bool {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	return exec.Command("systemctl", "is-failed", unit).Run() == nil
}

// currentTarget 解析 prefix/current 指向的绝对目录，用于失败回滚与日志留痕。
func (r *Runner) currentTarget() string {
	link := filepath.Join(r.prefix, "current")
	target, err := os.Readlink(link)
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(r.prefix, target)
	}
	if _, err := os.Stat(target); err != nil {
		return ""
	}
	return target
}

func (r *Runner) readDoc() *updateDoc {
	value, err := os.ReadFile(r.statePath)
	if err != nil {
		return nil
	}
	var doc updateDoc
	if err := json.Unmarshal(value, &doc); err != nil {
		return nil
	}
	return &doc
}

func (r *Runner) writeDoc(doc *updateDoc) {
	value, err := json.Marshal(doc)
	if err != nil {
		return
	}
	if err := os.MkdirAll(r.dataDir, 0o700); err != nil {
		return
	}
	_ = os.WriteFile(r.statePath, append(value, '\n'), 0o600)
}

func (r *Runner) readResult() updateResult {
	value, err := os.ReadFile(r.resultPath)
	if err != nil {
		return updateResult{Status: UpdateFailed}
	}
	var result updateResult
	if err := json.Unmarshal(value, &result); err != nil || result.Status == "" {
		return updateResult{Status: UpdateFailed}
	}
	return result
}

// resultReady 判断结果文件是否属于当前这次更新：结果必须是在状态文件（本次更新
// 开始时写入）之后落地的，否则说明它还是上一次更新的残留。
func (r *Runner) resultReady() bool {
	result, err := os.Stat(r.resultPath)
	if err != nil {
		return false
	}
	state, err := os.Stat(r.statePath)
	if err != nil {
		return true
	}
	return !result.ModTime().Before(state.ModTime())
}

func (r *Runner) resetLog() {
	if err := os.MkdirAll(r.dataDir, 0o700); err != nil {
		return
	}
	_ = os.WriteFile(r.logPath, nil, 0o600)
}

func (r *Runner) appendLine(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	file, err := os.OpenFile(r.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	_, _ = fmt.Fprintf(file, "[%s] %s\n", time.Now().Format("15:04:05"), line)
}

func (r *Runner) tailLog() []string {
	file, err := os.Open(r.logPath)
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	if info, err := file.Stat(); err == nil && info.Size() > updateTailBytes {
		if _, err := file.Seek(info.Size()-updateTailBytes, io.SeekStart); err == nil {
			// 丢弃截断处的半行，避免把一行日志切成两半。
			_, _ = bufio.NewReader(file).ReadString('\n')
		}
	}
	reader := bufio.NewReader(file)
	lines := make([]string, 0, 64)
	for {
		line, err := reader.ReadString('\n')
		trimmed := cleanLogLine(line)
		if trimmed != "" {
			lines = append(lines, trimmed)
		}
		if err != nil {
			break
		}
	}
	if len(lines) > updateTailLines {
		lines = lines[len(lines)-updateTailLines:]
	}
	return lines
}

// cleanLogLine 去掉 ANSI 控制序列与回车（脚本进度条会把整行刷成噪音）。
func cleanLogLine(line string) string {
	line = ansiPattern.ReplaceAllString(line, "")
	line = strings.ReplaceAll(line, "\r", " ")
	return strings.TrimSpace(line)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func stamp(value time.Time) string { return value.Format(time.RFC3339) }

func expired(value string) bool {
	if value == "" {
		return true
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return true
	}
	return time.Now().After(parsed)
}
