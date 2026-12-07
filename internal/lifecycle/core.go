// Package lifecycle starts and supervises the router-specific Mihomo process.
package lifecycle

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const socketReadyTimeout = 10 * time.Second

// Go runtime knobs for the core child process. Small-memory router devices
// benefit from an aggressive soft heap cap: without it the Go GC lets the
// heap grow until it dwarfs the working set on low-RAM hardware.
const (
	defaultCoreMemLimit = "64MiB" // GOMEMLIMIT soft limit（仅作**保守起始值**）
	defaultCoreGOGC     = "50"    // GOGC target percent

	// envMemLimitAuto 告诉内核：注入的 GOMEMLIMIT 只是保守起始值，不是运维显式
	// 设的上限 —— memguard 可以按设备**当前可用内存**把它抬上去（内存紧张时它本来
	// 就会往下压），从而实现「全自动随内存浮动」。
	//
	// 不设这个标记时（面板填了「内核内存天花板」 / LFEXP_CORE_GOMEMLIMIT）该值是
	// 硬顶，内核绝不超出。
	//
	// 2026-09-29 踩过：249 内存从 592MB 升到 2G，但 daemon 无条件注入 64MiB 且
	// memguard「已有更保守值就不抬高」，导致所有配额仍按 64MiB 推导。
	envMemLimitAuto = "LFEXP_CORE_GOMEMLIMIT_AUTO"
)

// CoreOptions describes a self-contained Mihomo process launched by
// lfrouterd. It only uses the encrypted configuration socket entrypoint.
type CoreOptions struct {
	Binary     string
	DataDir    string
	SocketPath string
	SecretPath string
	Output     io.Writer
	// MemoryLimit/GOGC override the process heap soft limit; empty falls back
	// to the LFEXP_CORE_* environment variables, then the built-in defaults.
	MemoryLimit string
	GOGC        string
	// MemCeilingMB 是用户在 Web 上选的「内核堆上限」（MiB，0 = 未设置）。
	//
	// 它与 MemoryLimit 语义不同：MemoryLimit 只是 Go 堆软上限，而 MemCeilingMB
	// 表达的是「这台设备扛得住多少」—— 内核的内存治理会用它**抬高**自动推导的
	// 天花板（否则用户调大没有任何效果：自动推导仍按内置 256MiB 封顶）。
	MemCeilingMB int
}

// CoreProcess is an asynchronously supervised Mihomo child process.
type CoreProcess struct {
	command *exec.Cmd
	done    chan struct{}
	stop    sync.Once
	mu      sync.RWMutex
	err     error
}

// Start launches the core and waits until it creates its private Unix socket.
// The child inherits the parent environment plus conservative Go memory
// knobs (GOMEMLIMIT/GOGC) so steady-state RSS stays bounded on small-memory
// router hardware. Both are overridable via LFEXP_CORE_GOMEMLIMIT and
// LFEXP_CORE_GOGC.
func Start(options CoreOptions) (*CoreProcess, error) {
	if options.Binary == "" || options.DataDir == "" || options.SocketPath == "" || options.SecretPath == "" {
		return nil, errors.New("lifecycle: core binary, data directory, socket, and secret are required")
	}
	if err := os.MkdirAll(options.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("lifecycle: create core data directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(options.SocketPath), 0o700); err != nil {
		return nil, fmt.Errorf("lifecycle: create socket directory: %w", err)
	}
	command := exec.Command(
		options.Binary,
		"-d", options.DataDir,
		"-lfexp-config-socket", options.SocketPath,
		"-lfexp-config-secret-file", options.SecretPath,
	)
	// mihomo 首次启动无配置时会用**相对路径**在当前工作目录落一个初始
	// config.yaml；只读 rootfs 的设备（小米 miwifi 实测）因此直接 fatal：
	// "can't create file config.yaml: read-only file system"。把子进程工作
	// 目录固定到可写的核心数据目录，配置就落在自己家目录里。
	command.Dir = options.DataDir
	command.Stdout = options.Output
	command.Stderr = options.Output
	// Soft heap bounds: GOMEMLIMIT makes the GC reclaim earlier, lowering
	// steady-state RSS dramatically on low-RAM devices without hard OOM.
	memLimit, memLimitExplicit := resolveCoreMemLimit(options)
	gogc := options.GOGC
	if gogc == "" {
		gogc = envOr("LFEXP_CORE_GOGC", defaultCoreGOGC)
	}
	command.Env = append(os.Environ(),
		"GOMEMLIMIT="+memLimit,
		"GOGC="+gogc,
	)
	if !memLimitExplicit {
		// 保守起始值：允许内核按可用内存动态抬高（内存紧张时自然会压低）。
		command.Env = append(command.Env, envMemLimitAuto+"=1")
	}
	if options.MemCeilingMB > 0 {
		command.Env = append(command.Env, fmt.Sprintf("LFEXP_CORE_MEM_CEILING=%d", options.MemCeilingMB))
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("lifecycle: start core: %w", err)
	}
	process := &CoreProcess{command: command, done: make(chan struct{})}
	go process.wait()
	if err := waitForSocket(process, options.SocketPath, socketReadyTimeout); err != nil {
		_ = process.Stop()
		return nil, err
	}
	return process, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// resolveCoreMemLimit 决定给内核的 GOMEMLIMIT，以及它是否属于「显式硬顶」。
//
// 优先级：options.MemoryLimit（面板/调用方）→ LFEXP_CORE_GOMEMLIMIT → 面板的
// MemCeilingMB → 保守兜底 defaultCoreMemLimit。
//
// 返回 explicit=true 表示这是运维明确设的上限（硬顶，memguard 不得抬高）；
// 返回 false 时调用方会附 envMemLimitAuto，允许内核按可用内存动态调整。
func resolveCoreMemLimit(options CoreOptions) (limit string, explicit bool) {
	if options.MemoryLimit != "" {
		return options.MemoryLimit, true
	}
	if v := os.Getenv("LFEXP_CORE_GOMEMLIMIT"); v != "" {
		return v, true
	}
	if options.MemCeilingMB > 0 {
		// 面板的「内核内存天花板」就是硬顶：之前只下发了 LFEXP_CORE_MEM_CEILING
		// 抬 MaxBudget，却没有相应抬高 GOMEMLIMIT，于是「已有更保守值就不抬高」
		// 使该设置从未真正生效过。
		return fmt.Sprintf("%dMiB", options.MemCeilingMB), true
	}
	return defaultCoreMemLimit, false
}

// Done is closed when the core exits. Call Err after Done is closed to obtain
// the exit result without consuming it.
func (p *CoreProcess) Done() <-chan struct{} { return p.done }

// Err returns the child process exit result after Done is closed.
func (p *CoreProcess) Err() error {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.err
}

// Stop requests an orderly core shutdown and waits for process exit.
// A SIGTERM-initiated exit is a normal shutdown, not an error, so callers can
// use Stop() for restarts without treating the signal as a failure.
func (p *CoreProcess) Stop() error {
	p.stop.Do(func() {
		if p.command.Process != nil {
			_ = p.command.Process.Signal(syscall.SIGTERM)
		}
	})
	<-p.done
	err := p.Err()
	if err == nil {
		return nil
	}
	// exec.Cmd.Wait returns *exec.ExitError whose ProcessState holds the
	// signal; a terminated-by-us process is a clean stop.
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return nil
		}
	}
	return err
}

func (p *CoreProcess) wait() {
	err := p.command.Wait()
	p.mu.Lock()
	p.err = err
	p.mu.Unlock()
	close(p.done)
}

func waitForSocket(process *CoreProcess, path string, timeout time.Duration) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	poll := time.NewTicker(25 * time.Millisecond)
	defer poll.Stop()
	for {
		if info, err := os.Stat(path); err == nil && info.Mode()&os.ModeSocket != 0 && info.Mode().Perm() == 0o600 {
			return nil
		}
		select {
		case <-process.Done():
			return fmt.Errorf("lifecycle: core exited before socket was ready: %w", process.Err())
		case <-deadline.C:
			return errors.New("lifecycle: timed out waiting for core configuration socket")
		case <-poll.C:
		}
	}
}
