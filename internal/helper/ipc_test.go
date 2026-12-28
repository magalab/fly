package helper

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/magalab/fly/internal/engine/adapter"
)

type fakeHelperEngine struct {
	running bool
	cfgPath string
}

func (f *fakeHelperEngine) Start(_ context.Context, cfg adapter.EngineConfig) error {
	f.running = true
	f.cfgPath = cfg.ConfigPath
	return nil
}
func (f *fakeHelperEngine) Stop(context.Context) error {
	f.running = false
	return nil
}
func (f *fakeHelperEngine) Reload(context.Context, string) error { return nil }
func (f *fakeHelperEngine) Status() adapter.EngineStatus {
	if f.running {
		return adapter.EngineStatus{State: adapter.StateRunning, PID: 1234, Version: "test"}
	}
	return adapter.EngineStatus{State: adapter.StateStopped}
}
func (f *fakeHelperEngine) GetProxies(context.Context) ([]adapter.Proxy, error)   { return nil, nil }
func (f *fakeHelperEngine) GetGroups(context.Context) ([]adapter.ProxyGroup, error) { return nil, nil }
func (f *fakeHelperEngine) SelectProxy(context.Context, string, string) error      { return nil }
func (f *fakeHelperEngine) SetMode(context.Context, string) error                       { return nil }
func (f *fakeHelperEngine) GetConnections(context.Context) ([]adapter.Connection, error) { return nil, nil }
func (f *fakeHelperEngine) CloseConnection(context.Context, string) error               { return nil }
func (f *fakeHelperEngine) CloseAllConnections(context.Context) error                   { return nil }
func (f *fakeHelperEngine) TestDelay(context.Context, string, string, time.Duration) (time.Duration, error) {
	return 0, nil
}
func (f *fakeHelperEngine) StreamTraffic(context.Context, func(adapter.TrafficSample)) error {
	return nil
}
func (f *fakeHelperEngine) Logs() []string { return nil }

func TestHelperIPCStartStopHealth(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix socket test skipped on windows")
	}

	sock := filepath.Join("/tmp", "fly-helper-test.sock")
	_ = os.Remove(sock)
	t.Cleanup(func() { _ = os.Remove(sock) })

	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	fe := &fakeHelperEngine{}
	srv := NewServer(fe)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	cfgFile := filepath.Join(t.TempDir(), "base.yaml")
	if err := os.WriteFile(cfgFile, []byte("mixed-port: 7890\nmode: rule\nrules:\n  - MATCH,DIRECT\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	client := NewUnixClient(sock)
	ctx := context.Background()

	h, err := client.Health(ctx)
	if err != nil || !h.OK || h.Running {
		t.Fatalf("initial Health = %+v, err=%v", h, err)
	}

	h2, err := client.StartTUN(ctx, StartTUNRequest{
		BinaryPath: "/usr/local/bin/mihomo",
		WorkDir:    t.TempDir(),
		ConfigPath: cfgFile,
		MixedPort:  7890,
	})
	if err != nil || !h2.Running || h2.PID != 1234 {
		t.Fatalf("StartTUN = %+v, err=%v", h2, err)
	}

	if err := client.StopTUN(ctx); err != nil {
		t.Fatalf("StopTUN: %v", err)
	}
	h3, err := client.Health(ctx)
	if err != nil || h3.Running {
		t.Fatalf("post-stop Health = %+v, err=%v", h3, err)
	}
}
