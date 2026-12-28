package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/engine/mihomo"
)

// DefaultSocketPath is the Unix domain socket path used on macOS and Linux.
const DefaultSocketPath = "/tmp/fly-helper.sock"

// DefaultWindowsAddr is the loopback address used by the Windows Service helper.
const DefaultWindowsAddr = "127.0.0.1:47891"

// StartTUNRequest tells the privileged helper how to launch Mihomo with TUN enabled.
type StartTUNRequest struct {
	BinaryPath string `json:"binary_path"`
	WorkDir    string `json:"work_dir"`
	ConfigPath string `json:"config_path"`
	MixedPort  int    `json:"mixed_port"`
}

// HealthResponse reports whether the helper daemon is reachable and whether TUN is active.
type HealthResponse struct {
	OK      bool                `json:"ok"`
	State   adapter.EngineState `json:"state"`
	Running bool                `json:"running"`
	PID     int                 `json:"pid"`
	Version string              `json:"version"`
}

// Server serves local IPC requests inside the privileged fly-helper daemon.
type Server struct {
	mu         sync.Mutex
	engine     adapter.Engine
	tunCfgFile string
	httpSrv    *http.Server
}

// NewServer constructs a helper IPC server backed by a Mihomo subprocess adapter.
func NewServer(engine adapter.Engine) *Server {
	if engine == nil {
		engine = mihomo.NewSubprocessAdapter()
	}
	s := &Server{engine: engine}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/tun/start", s.handleStartTUN)
	mux.HandleFunc("/tun/stop", s.handleStopTUN)
	s.httpSrv = &http.Server{Handler: mux}
	return s
}

// Serve accepts IPC connections on ln until Shutdown is called.
func (s *Server) Serve(ln net.Listener) error {
	return s.httpSrv.Serve(ln)
}

// Shutdown stops any active TUN kernel and closes the IPC server.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	_ = s.engine.Stop(ctx)
	if s.tunCfgFile != "" {
		_ = os.Remove(s.tunCfgFile)
		s.tunCfgFile = ""
	}
	s.mu.Unlock()
	return s.httpSrv.Shutdown(ctx)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	st := s.engine.Status()
	_ = json.NewEncoder(w).Encode(HealthResponse{
		OK:      true,
		State:   st.State,
		Running: st.State == adapter.StateRunning,
		PID:     st.PID,
		Version: st.Version,
	})
}

func (s *Server) handleStartTUN(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req StartTUNRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.BinaryPath) == "" || strings.TrimSpace(req.ConfigPath) == "" {
		http.Error(w, "binary_path and config_path are required", http.StatusBadRequest)
		return
	}

	raw, err := os.ReadFile(req.ConfigPath)
	if err != nil {
		http.Error(w, "read config: "+err.Error(), http.StatusBadRequest)
		return
	}

	tunYAML, err := config.Merge(raw, config.Override{
		TUN: map[string]any{
			"enable":                true,
			"stack":                 "system",
			"auto-route":            true,
			"auto-detect-interface": true,
			"dns-hijack":            []string{"any:53"},
		},
		DNS: map[string]any{
			"enable":        true,
			"enhanced-mode": "fake-ip",
		},
	})
	if err != nil {
		http.Error(w, "merge TUN config: "+err.Error(), http.StatusBadRequest)
		return
	}

	workDir := req.WorkDir
	if workDir == "" {
		workDir = filepath.Dir(req.ConfigPath)
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		http.Error(w, "create work dir: "+err.Error(), http.StatusInternalServerError)
		return
	}

	tunPath := filepath.Join(workDir, fmt.Sprintf("fly-tun-%d.yaml", time.Now().UnixNano()))
	if err := os.WriteFile(tunPath, tunYAML, 0o600); err != nil {
		http.Error(w, "write TUN config: "+err.Error(), http.StatusInternalServerError)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	_ = s.engine.Stop(r.Context())
	if s.tunCfgFile != "" {
		_ = os.Remove(s.tunCfgFile)
	}
	s.tunCfgFile = tunPath

	if err := s.engine.Start(r.Context(), adapter.EngineConfig{
		BinaryPath: req.BinaryPath,
		WorkDir:    workDir,
		ConfigPath: tunPath,
		MixedPort:  req.MixedPort,
	}); err != nil {
		_ = os.Remove(tunPath)
		s.tunCfgFile = ""
		http.Error(w, "start TUN engine: "+err.Error(), http.StatusInternalServerError)
		return
	}

	st := s.engine.Status()
	_ = json.NewEncoder(w).Encode(HealthResponse{
		OK:      true,
		State:   st.State,
		Running: st.State == adapter.StateRunning,
		PID:     st.PID,
		Version: st.Version,
	})
}

func (s *Server) handleStopTUN(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.engine.Stop(r.Context())
	if s.tunCfgFile != "" {
		_ = os.Remove(s.tunCfgFile)
		s.tunCfgFile = ""
	}
	if err != nil {
		http.Error(w, "stop TUN engine: "+err.Error(), http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(HealthResponse{OK: true, State: adapter.StateStopped})
}

// Client talks to the local privileged fly-helper service from the unprivileged UI.
type Client struct {
	httpClient *http.Client
	baseURL    string
}

// NewDefaultClient creates a Client targeting the current platform's default helper endpoint.
func NewDefaultClient() *Client {
	if runtime.GOOS == "windows" {
		return NewTCPClient(DefaultWindowsAddr)
	}
	return NewUnixClient(DefaultSocketPath)
}

// NewUnixClient creates a Client connected to a Unix domain socket.
func NewUnixClient(socketPath string) *Client {
	return &Client{
		baseURL: "http://unix",
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", socketPath)
				},
			},
		},
	}
}

// NewTCPClient creates a Client connected to a loopback TCP address.
func NewTCPClient(addr string) *Client {
	return &Client{
		baseURL:    "http://" + addr,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// Health checks whether the privileged helper service is running and reachable.
func (c *Client) Health(ctx context.Context) (HealthResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/health", nil)
	if err != nil {
		return HealthResponse{}, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return HealthResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return HealthResponse{}, fmt.Errorf("helper health HTTP %d", resp.StatusCode)
	}
	var out HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return HealthResponse{}, err
	}
	return out, nil
}

// StartTUN requests the privileged helper to launch Mihomo with TUN enabled.
func (c *Client) StartTUN(ctx context.Context, reqBody StartTUNRequest) (HealthResponse, error) {
	payload, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/tun/start", bytes.NewReader(payload))
	if err != nil {
		return HealthResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return HealthResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return HealthResponse{}, errors.New(strings.TrimSpace(string(msg)))
	}
	var out HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return HealthResponse{}, err
	}
	return out, nil
}

// StopTUN requests the privileged helper to stop the TUN Mihomo instance.
func (c *Client) StopTUN(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/tun/stop", nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return errors.New(strings.TrimSpace(string(msg)))
	}
	return nil
}
