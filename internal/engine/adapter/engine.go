package adapter

import (
	"context"
	"time"
)

// EngineState represents the lifecycle state of a proxy engine.
type EngineState string

const (
	StateStopped   EngineState = "stopped"
	StateStarting  EngineState = "starting"
	StateRunning   EngineState = "running"
	StateReloading EngineState = "reloading"
	StateStopping  EngineState = "stopping"
	StateError     EngineState = "error"
)

// EngineConfig describes how to launch or configure an engine instance.
// It intentionally avoids leaking HTTP/subprocess details into business logic.
type EngineConfig struct {
	BinaryPath string
	WorkDir    string
	ConfigPath string
	MixedPort  int
	// TunFD, when > 0 (e.g. from Android VpnService.Builder.establish()),
	// is inherited by Mihomo as file descriptor 3 for native TUN mode.
	TunFD int
}

// EngineStatus captures a point-in-time snapshot of engine health and metadata.
type EngineStatus struct {
	State      EngineState
	Version    string
	PID        int
	MixedPort  int
	StartedAt  time.Time
	LastError  string
	ConfigPath string
}

// Proxy represents an individual proxy node or built-in policy (DIRECT/REJECT).
type Proxy struct {
	Name    string
	Type    string
	UDP     bool
	Alive   bool
	DelayMs int // -1 if untested or failed
}

// ProxyGroup represents a selectable or automatic group of proxies.
type ProxyGroup struct {
	Name string
	Type string
	Now  string
	All  []string
}

// TrafficSample represents instantaneous upload/download bytes per second.
type TrafficSample struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

// Connection represents a live active network connection tracked by Mihomo.
type Connection struct {
	ID       string
	Host     string
	Network  string
	Rule     string
	Chain    string
	Upload   int64
	Download int64
}

// Engine is the unified kernel abstraction shared across desktop (subprocess)
// and mobile (embedded Go library) implementations.
type Engine interface {
	Start(ctx context.Context, cfg EngineConfig) error
	Stop(ctx context.Context) error
	Reload(ctx context.Context, configPath string) error

	Status() EngineStatus
	GetProxies(ctx context.Context) ([]Proxy, error)
	GetGroups(ctx context.Context) ([]ProxyGroup, error)

	SelectProxy(ctx context.Context, group string, proxy string) error
	SetMode(ctx context.Context, mode string) error
	GetConnections(ctx context.Context) ([]Connection, error)
	CloseConnection(ctx context.Context, id string) error
	CloseAllConnections(ctx context.Context) error
	TestDelay(ctx context.Context, proxy string, testURL string, timeout time.Duration) (time.Duration, error)
	StreamTraffic(ctx context.Context, onSample func(TrafficSample)) error

	Logs() []string
}
