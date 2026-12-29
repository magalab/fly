package mihomo

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/engine/adapter"
	"gopkg.in/yaml.v3"
)

const (
	defaultMaxLogLines = 500
	readyTimeout       = 8 * time.Second
	stopTimeout        = 3 * time.Second
)

// SubprocessAdapter manages a standalone Mihomo child process and communicates
// over a protected local Unix domain socket (macOS/Linux) or random localhost
// TCP port (Windows) with a per-launch random secret.
type SubprocessAdapter struct {
	mu           sync.RWMutex
	cmd          *exec.Cmd
	status       adapter.EngineStatus
	cfg          adapter.EngineConfig
	runtimeCfg   string
	socketPath   string
	tcpAddr      string
	secret       string
	httpClient   *http.Client
	baseURL      string
	logs         []string
	maxLogLines  int
	onLog        func(line string)
	onUnexpected func(err error)
	stopping     bool
}

// Option configures optional callbacks or limits on SubprocessAdapter.
type Option func(*SubprocessAdapter)

// WithLogHandler registers a callback invoked whenever Mihomo emits a log line.
func WithLogHandler(fn func(line string)) Option {
	return func(a *SubprocessAdapter) { a.onLog = fn }
}

// WithUnexpectedExitHandler registers a callback invoked if Mihomo exits unexpectedly.
func WithUnexpectedExitHandler(fn func(err error)) Option {
	return func(a *SubprocessAdapter) { a.onUnexpected = fn }
}

// NewSubprocessAdapter creates a new Mihomo subprocess engine adapter.
func NewSubprocessAdapter(opts ...Option) *SubprocessAdapter {
	a := &SubprocessAdapter{
		status:      adapter.EngineStatus{State: adapter.StateStopped},
		maxLogLines: defaultMaxLogLines,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(a)
		}
	}
	return a
}

func (a *SubprocessAdapter) Start(ctx context.Context, cfg adapter.EngineConfig) error {
	a.mu.Lock()
	if a.cmd != nil && a.status.State == adapter.StateRunning {
		a.mu.Unlock()
		return errors.New("mihomo is already running")
	}
	if strings.TrimSpace(cfg.BinaryPath) == "" {
		a.mu.Unlock()
		return errors.New("mihomo binary path is required")
	}
	if strings.TrimSpace(cfg.ConfigPath) == "" {
		a.mu.Unlock()
		return errors.New("config path is required")
	}
	if cfg.WorkDir == "" {
		cfg.WorkDir = filepath.Dir(cfg.ConfigPath)
	}
	if err := os.MkdirAll(cfg.WorkDir, 0o700); err != nil {
		a.mu.Unlock()
		return fmt.Errorf("create work dir: %w", err)
	}

	secret, err := randomSecret()
	if err != nil {
		a.mu.Unlock()
		return fmt.Errorf("generate controller secret: %w", err)
	}

	var socketPath, tcpAddr, baseURL string
	var transport *http.Transport

	if runtime.GOOS != "windows" && runtime.GOOS != "android" {
		// Keep Unix socket path short to stay well under macOS's 104-byte sun_path limit.
		sockDir := "/tmp"
		if info, err := os.Stat(sockDir); err != nil || !info.IsDir() {
			sockDir = os.TempDir()
		}
		socketPath = filepath.Join(sockDir, fmt.Sprintf("fly-ctl-%d-%s.sock", os.Getpid(), secret[:8]))
		_ = os.Remove(socketPath)
		baseURL = "http://unix"
		transport = &http.Transport{
			DialContext: func(dialCtx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(dialCtx, "unix", socketPath)
			},
		}
	} else {
		port, err := pickFreePort()
		if err != nil {
			a.mu.Unlock()
			return fmt.Errorf("pick controller port: %w", err)
		}
		tcpAddr = fmt.Sprintf("127.0.0.1:%d", port)
		baseURL = "http://" + tcpAddr
		transport = &http.Transport{}
	}

	runtimeCfgPath, err := renderRuntimeConfig(cfg, socketPath, tcpAddr, secret)
	if err != nil {
		a.mu.Unlock()
		return err
	}

	// Validate before launching to fail fast on broken YAML.
	// When TunFD > 0, validate the base config (before tun.file-descriptor: 3 injection)
	// because mihomo -t does not inherit the live TUN file descriptor.
	validatePath := runtimeCfgPath
	if cfg.TunFD > 0 {
		validatePath = cfg.ConfigPath
	}
	if err := config.ValidateWithMihomo(ctx, cfg.BinaryPath, cfg.WorkDir, validatePath); err != nil {
		_ = os.Remove(runtimeCfgPath)
		a.mu.Unlock()
		return err
	}

	cmd := exec.Command(cfg.BinaryPath, "-d", cfg.WorkDir, "-f", runtimeCfgPath)
	hideWindow(cmd)
	var tunFile *os.File
	if cfg.TunFD > 0 {
		dupFD, err := dupFDForChild(cfg.TunFD)
		if err != nil {
			_ = os.Remove(runtimeCfgPath)
			a.mu.Unlock()
			return fmt.Errorf("dup tun fd %d: %w", cfg.TunFD, err)
		}
		tunFile = os.NewFile(uintptr(dupFD), "fly-tun")
		// ExtraFiles[0] is always inherited as fd 3 by the child process.
		cmd.ExtraFiles = []*os.File{tunFile}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		if tunFile != nil {
			_ = tunFile.Close()
		}
		_ = os.Remove(runtimeCfgPath)
		a.mu.Unlock()
		return fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		if tunFile != nil {
			_ = tunFile.Close()
		}
		_ = os.Remove(runtimeCfgPath)
		a.mu.Unlock()
		return fmt.Errorf("stderr pipe: %w", err)
	}

	a.status = adapter.EngineStatus{
		State:      adapter.StateStarting,
		MixedPort:  cfg.MixedPort,
		ConfigPath: cfg.ConfigPath,
	}
	a.cfg = cfg
	a.runtimeCfg = runtimeCfgPath
	a.socketPath = socketPath
	a.tcpAddr = tcpAddr
	a.secret = secret
	a.baseURL = baseURL
	a.httpClient = &http.Client{Transport: transport, Timeout: 10 * time.Second}
	a.stopping = false

	if err := cmd.Start(); err != nil {
		if tunFile != nil {
			_ = tunFile.Close()
		}
		a.status.State = adapter.StateError
		a.status.LastError = err.Error()
		_ = os.Remove(runtimeCfgPath)
		a.mu.Unlock()
		return fmt.Errorf("start mihomo: %w", err)
	}
	if tunFile != nil {
		// Child process has inherited fd 3; release parent's duplicated copy.
		_ = tunFile.Close()
	}

	a.cmd = cmd
	a.status.PID = cmd.Process.Pid
	a.mu.Unlock()

	go a.streamLogs(stdout)
	go a.streamLogs(stderr)

	waitDone := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		waitDone <- err
		a.handleExit(cmd, err)
	}()

	version, err := a.waitReady(ctx, waitDone)
	if err != nil {
		_ = a.Stop(context.Background())
		return err
	}

	a.mu.Lock()
	a.status.State = adapter.StateRunning
	a.status.Version = version
	a.status.StartedAt = time.Now()
	a.status.LastError = ""
	a.mu.Unlock()

	return nil
}

func (a *SubprocessAdapter) Stop(ctx context.Context) error {
	a.mu.Lock()
	cmd := a.cmd
	if cmd == nil {
		a.status.State = adapter.StateStopped
		a.status.PID = 0
		a.cleanupFilesLocked()
		a.mu.Unlock()
		return nil
	}
	a.stopping = true
	a.status.State = adapter.StateStopping
	a.mu.Unlock()

	if cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}

	deadline := time.NewTimer(stopTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		a.mu.RLock()
		stillRunning := a.cmd == cmd
		a.mu.RUnlock()
		if !stillRunning {
			break
		}
		select {
		case <-ctx.Done():
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			return ctx.Err()
		case <-deadline.C:
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		case <-ticker.C:
		}
	}

	a.mu.Lock()
	a.status.State = adapter.StateStopped
	a.status.PID = 0
	a.cleanupFilesLocked()
	a.mu.Unlock()
	return nil
}

func (a *SubprocessAdapter) Reload(ctx context.Context, configPath string) error {
	a.mu.Lock()
	if a.status.State != adapter.StateRunning {
		a.mu.Unlock()
		return errors.New("mihomo is not running")
	}
	cfg := a.cfg
	cfg.ConfigPath = configPath
	socketPath := a.socketPath
	tcpAddr := a.tcpAddr
	secret := a.secret
	a.status.State = adapter.StateReloading
	a.mu.Unlock()

	newRuntimeCfg, err := renderRuntimeConfig(cfg, socketPath, tcpAddr, secret)
	if err != nil {
		a.restoreRunningState(err)
		return err
	}
	if err := config.ValidateWithMihomo(ctx, cfg.BinaryPath, cfg.WorkDir, newRuntimeCfg); err != nil {
		_ = os.Remove(newRuntimeCfg)
		a.restoreRunningState(err)
		return err
	}

	absPath, err := filepath.Abs(newRuntimeCfg)
	if err != nil {
		_ = os.Remove(newRuntimeCfg)
		a.restoreRunningState(err)
		return err
	}

	payload, _ := json.Marshal(map[string]string{"path": absPath})
	if err := a.doJSON(ctx, http.MethodPut, "/configs?force=true", payload, nil); err != nil {
		_ = os.Remove(newRuntimeCfg)
		a.restoreRunningState(err)
		return fmt.Errorf("reload mihomo config: %w", err)
	}

	a.mu.Lock()
	oldRuntime := a.runtimeCfg
	a.runtimeCfg = newRuntimeCfg
	a.cfg.ConfigPath = configPath
	a.status.ConfigPath = configPath
	a.status.State = adapter.StateRunning
	a.status.LastError = ""
	a.mu.Unlock()

	if oldRuntime != "" && oldRuntime != newRuntimeCfg {
		_ = os.Remove(oldRuntime)
	}
	return nil
}

func (a *SubprocessAdapter) Status() adapter.EngineStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.status
}

func (a *SubprocessAdapter) Logs() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]string, len(a.logs))
	copy(out, a.logs)
	return out
}

func (a *SubprocessAdapter) streamLogs(r io.Reader) {
	scanner := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 512*1024)
	for scanner.Scan() {
		line := scanner.Text()
		a.mu.Lock()
		a.logs = append(a.logs, line)
		if len(a.logs) > a.maxLogLines {
			a.logs = a.logs[len(a.logs)-a.maxLogLines:]
		}
		cb := a.onLog
		a.mu.Unlock()
		if cb != nil {
			cb(line)
		}
	}
}

func (a *SubprocessAdapter) handleExit(cmd *exec.Cmd, err error) {
	a.mu.Lock()
	if a.cmd != cmd {
		a.mu.Unlock()
		return
	}
	a.cmd = nil
	wasStopping := a.stopping
	cb := a.onUnexpected
	if wasStopping {
		a.status.State = adapter.StateStopped
	} else {
		a.status.State = adapter.StateError
		if err != nil {
			a.status.LastError = err.Error()
		} else {
			a.status.LastError = "process exited unexpectedly"
		}
	}
	a.status.PID = 0
	a.cleanupFilesLocked()
	a.mu.Unlock()

	if !wasStopping && cb != nil {
		cb(err)
	}
}

func (a *SubprocessAdapter) restoreRunningState(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cmd != nil {
		a.status.State = adapter.StateRunning
		if err != nil {
			a.status.LastError = err.Error()
		}
	}
}

func (a *SubprocessAdapter) cleanupFilesLocked() {
	if a.socketPath != "" {
		_ = os.Remove(a.socketPath)
	}
	if a.runtimeCfg != "" {
		_ = os.Remove(a.runtimeCfg)
		a.runtimeCfg = ""
	}
}

func renderRuntimeConfig(cfg adapter.EngineConfig, socketPath, tcpAddr, secret string) (string, error) {
	raw, err := os.ReadFile(cfg.ConfigPath)
	if err != nil {
		return "", fmt.Errorf("read config %s: %w", cfg.ConfigPath, err)
	}

	ov := config.Override{
		Secret: &secret,
	}
	if cfg.MixedPort > 0 {
		p := cfg.MixedPort
		ov.MixedPort = &p
	}
	if socketPath != "" {
		emptyTCP := ""
		ov.ExternalController = &emptyTCP
		ov.ExternalControllerUnix = &socketPath
	} else if tcpAddr != "" {
		ov.ExternalController = &tcpAddr
	}

	merged, err := config.Merge(raw, ov)
	if err != nil {
		return "", err
	}

	if cfg.TunFD > 0 {
		merged, err = injectAndroidTunConfig(merged)
		if err != nil {
			return "", err
		}
	}

	tmpPath := filepath.Join(cfg.WorkDir, fmt.Sprintf("runtime-config-%d.yaml", time.Now().UnixNano()))
	if err := os.WriteFile(tmpPath, merged, 0o600); err != nil {
		return "", fmt.Errorf("write runtime config: %w", err)
	}
	return tmpPath, nil
}

func injectAndroidTunConfig(raw []byte) ([]byte, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse yaml for android tun: %w", err)
	}
	if doc == nil {
		doc = make(map[string]any)
	}
	// Avoid self-binding conflict when subscription defines port/socks-port
	// alongside Fly's mixed-port.
	delete(doc, "port")
	delete(doc, "socks-port")
	doc["find-process-mode"] = "off"
	doc["tun"] = map[string]any{
		"enable":                true,
		"stack":                 "gvisor",
		"file-descriptor":       3,
		"auto-route":            false,
		"auto-detect-interface": false,
		"mtu":                   9000,
		"dns-hijack":            []string{"any:53"},
	}
	if _, hasDNS := doc["dns"]; !hasDNS {
		doc["dns"] = map[string]any{
			"enable":        true,
			"listen":        "0.0.0.0:1053",
			"enhanced-mode": "fake-ip",
			"fake-ip-range": "198.18.0.1/16",
			"nameserver":    []string{"223.5.5.5", "8.8.8.8"},
		}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("marshal android tun yaml: %w", err)
	}
	return out, nil
}

func randomSecret() (string, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func pickFreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}
