package runtime

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/magalab/fly/internal/engine/adapter"
)

type fakeEngine struct {
	mu     sync.Mutex
	status adapter.EngineStatus
}

func (f *fakeEngine) Start(_ context.Context, cfg adapter.EngineConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = adapter.EngineStatus{
		State:      adapter.StateRunning,
		Version:    "mihomo-test",
		ConfigPath: cfg.ConfigPath,
		StartedAt:  time.Now(),
	}
	return nil
}

func (f *fakeEngine) Stop(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status.State = adapter.StateStopped
	return nil
}

func (f *fakeEngine) Reload(_ context.Context, configPath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status.ConfigPath = configPath
	return nil
}

func (f *fakeEngine) Status() adapter.EngineStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *fakeEngine) GetProxies(context.Context) ([]adapter.Proxy, error)   { return nil, nil }
func (f *fakeEngine) GetGroups(context.Context) ([]adapter.ProxyGroup, error) { return nil, nil }
func (f *fakeEngine) SelectProxy(context.Context, string, string) error      { return nil }
func (f *fakeEngine) SetMode(context.Context, string) error                       { return nil }
func (f *fakeEngine) GetConnections(context.Context) ([]adapter.Connection, error) { return nil, nil }
func (f *fakeEngine) CloseConnection(context.Context, string) error               { return nil }
func (f *fakeEngine) CloseAllConnections(context.Context) error                   { return nil }
func (f *fakeEngine) TestDelay(context.Context, string, string, time.Duration) (time.Duration, error) {
	return 0, nil
}
func (f *fakeEngine) StreamTraffic(context.Context, func(adapter.TrafficSample)) error { return nil }
func (f *fakeEngine) Logs() []string                                                   { return nil }

func TestManagerLifecycleAndSubscription(t *testing.T) {
	fe := &fakeEngine{status: adapter.EngineStatus{State: adapter.StateStopped}}
	mgr := NewManager(fe)

	var seen []adapter.EngineState
	unsub := mgr.Subscribe(func(st adapter.EngineStatus) {
		seen = append(seen, st.State)
	})

	ctx := context.Background()
	if err := mgr.Start(ctx, adapter.EngineConfig{ConfigPath: "a.yaml"}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := mgr.Reload(ctx, "b.yaml"); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if err := mgr.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	unsub()
	_ = mgr.Start(ctx, adapter.EngineConfig{ConfigPath: "c.yaml"})

	want := []adapter.EngineState{adapter.StateRunning, adapter.StateRunning, adapter.StateStopped}
	if len(seen) != len(want) {
		t.Fatalf("seen states = %v, want %v", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Fatalf("seen[%d] = %s, want %s", i, seen[i], want[i])
		}
	}
}
