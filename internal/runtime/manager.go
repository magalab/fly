package runtime

import (
	"context"
	"sync"

	"github.com/magalab/fly/internal/engine/adapter"
)

// Manager coordinates the proxy engine lifecycle and broadcasts state changes
// to UI and platform layers without exposing kernel-specific details.
type Manager struct {
	mu          sync.RWMutex
	engine      adapter.Engine
	subscribers map[int]func(adapter.EngineStatus)
	nextSubID   int
}

// NewManager constructs a Runtime Manager around an Engine adapter.
func NewManager(engine adapter.Engine) *Manager {
	return &Manager{
		engine:      engine,
		subscribers: make(map[int]func(adapter.EngineStatus)),
	}
}

// Subscribe registers a listener for engine status changes and returns an
// unsubscribe function.
func (m *Manager) Subscribe(fn func(adapter.EngineStatus)) func() {
	m.mu.Lock()
	id := m.nextSubID
	m.nextSubID++
	m.subscribers[id] = fn
	m.mu.Unlock()

	return func() {
		m.mu.Lock()
		delete(m.subscribers, id)
		m.mu.Unlock()
	}
}

func (m *Manager) notify() {
	status := m.engine.Status()
	m.mu.RLock()
	subs := make([]func(adapter.EngineStatus), 0, len(m.subscribers))
	for _, fn := range m.subscribers {
		subs = append(subs, fn)
	}
	m.mu.RUnlock()

	for _, fn := range subs {
		fn(status)
	}
}

// Start launches the underlying engine and notifies listeners.
func (m *Manager) Start(ctx context.Context, cfg adapter.EngineConfig) error {
	err := m.engine.Start(ctx, cfg)
	m.notify()
	return err
}

// Stop stops the underlying engine and notifies listeners.
func (m *Manager) Stop(ctx context.Context) error {
	err := m.engine.Stop(ctx)
	m.notify()
	return err
}

// Reload reloads the active configuration on the running engine.
func (m *Manager) Reload(ctx context.Context, configPath string) error {
	err := m.engine.Reload(ctx, configPath)
	m.notify()
	return err
}

// Status returns the current engine status snapshot.
func (m *Manager) Status() adapter.EngineStatus {
	return m.engine.Status()
}

// Engine exposes the underlying Engine for proxy queries and actions.
func (m *Manager) Engine() adapter.Engine {
	return m.engine
}
