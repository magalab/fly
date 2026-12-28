package ios

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/magalab/fly/internal/config"
)

const (
	// BundleID is the main iOS application bundle identifier.
	BundleID = "tech.lury.fly"
	// TunnelBundleID is the NetworkExtension Packet Tunnel Provider bundle identifier.
	TunnelBundleID = "tech.lury.fly.tunnel"
	// AppGroupID is the shared App Group container identifier between App and Tunnel Extension.
	AppGroupID = "group.tech.lury.fly"
)

// TunnelState represents the lifecycle state of the iOS NEPacketTunnelProvider.
type TunnelState string

const (
	TunnelDisconnected  TunnelState = "disconnected"
	TunnelConnecting    TunnelState = "connecting"
	TunnelConnected     TunnelState = "connected"
	TunnelDisconnecting TunnelState = "disconnecting"
	TunnelError         TunnelState = "error"
)

// AppGroupPaths holds standardized file locations inside the shared App Group container.
type AppGroupPaths struct {
	RootDir      string
	ActiveConfig string
	StatusFile   string
	LogFile      string
}

// ResolveAppGroupPaths computes shared paths inside the iOS App Group container directory.
func ResolveAppGroupPaths(containerDir string) AppGroupPaths {
	return AppGroupPaths{
		RootDir:      containerDir,
		ActiveConfig: filepath.Join(containerDir, "active-ios.yaml"),
		StatusFile:   filepath.Join(containerDir, "tunnel-status.json"),
		LogFile:      filepath.Join(containerDir, "tunnel.log"),
	}
}

// ExtensionOptions controls memory-safe sanitization for iOS NetworkExtension's
// strict 15MB-50MB RAM limit.
type ExtensionOptions struct {
	MTU         int
	AddressCIDR string
}

// PrepareExtensionConfig sanitizes a Clash/Mihomo YAML config for safe in-process
// execution inside an iOS NetworkExtension (Packet Tunnel Provider):
//   - Disables external-controller TCP listener to avoid port/sandbox issues.
//   - Forces geodata-loader=memconservative and disables background geo-auto-update
//     to stay well within iOS's 15MB-50MB extension memory ceiling.
//   - Enables in-process TUN using gvisor userspace stack.
func PrepareExtensionConfig(rawYAML []byte, opts ExtensionOptions) ([]byte, error) {
	if opts.MTU <= 0 {
		opts.MTU = 4096
	}
	emptyCtrl := ""
	allowLan := false

	merged, err := config.Merge(rawYAML, config.Override{
		AllowLan:           &allowLan,
		ExternalController: &emptyCtrl,
		LogLevel:           "warning",
		TUN: map[string]any{
			"enable":                true,
			"stack":                 "gvisor",
			"auto-route":            false, // Managed by NEPacketTunnelNetworkSettings
			"auto-detect-interface": false,
			"mtu":                   opts.MTU,
			"dns-hijack":            []string{"any:53"},
		},
		DNS: map[string]any{
			"enable":        true,
			"enhanced-mode": "fake-ip",
		},
	})
	if err != nil {
		return nil, err
	}

	// Inject iOS memory-saving directives into top-level YAML.
	doc := make(map[string]any)
	if err := yaml.Unmarshal(merged, &doc); err != nil {
		return nil, err
	}
	doc["geodata-loader"] = "memconservative"
	doc["geo-auto-update"] = false
	doc["profile"] = map[string]any{
		"store-selected": true,
		"store-fake-ip":  false,
	}

	return yaml.Marshal(doc)
}

// EmbeddedRunner abstracts the in-process Go/Mihomo packet tunnel engine inside
// iOS PacketTunnelProvider (since iOS strictly forbids fork/exec subprocesses).
type EmbeddedRunner interface {
	StartInProcess(ctx context.Context, configYAML []byte, tunFD int) error
	StopInProcess(ctx context.Context) error
}

// TunnelStatus captures live iOS Packet Tunnel state.
type TunnelStatus struct {
	State       TunnelState
	ConnectedAt time.Time
	LastError   string
}

// PacketTunnelController manages the in-process tunnel inside the iOS extension.
type PacketTunnelController struct {
	mu     sync.RWMutex
	runner EmbeddedRunner
	status TunnelStatus
}

// NewPacketTunnelController constructs a controller for the iOS Packet Tunnel extension.
func NewPacketTunnelController(runner EmbeddedRunner) *PacketTunnelController {
	return &PacketTunnelController{
		runner: runner,
		status: TunnelStatus{State: TunnelDisconnected},
	}
}

// Status returns the current iOS tunnel status.
func (c *PacketTunnelController) Status() TunnelStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

// Start sanitizes rawYAML for iOS memory limits and launches the in-process runner.
func (c *PacketTunnelController) Start(ctx context.Context, rawYAML []byte, tunFD int, opts ExtensionOptions) error {
	if c.runner == nil {
		return errors.New("iOS embedded tunnel runner is not configured")
	}
	safeYAML, err := PrepareExtensionConfig(rawYAML, opts)
	if err != nil {
		return err
	}

	c.mu.Lock()
	c.status = TunnelStatus{State: TunnelConnecting}
	c.mu.Unlock()

	if err := c.runner.StartInProcess(ctx, safeYAML, tunFD); err != nil {
		c.mu.Lock()
		c.status = TunnelStatus{State: TunnelError, LastError: err.Error()}
		c.mu.Unlock()
		return err
	}

	c.mu.Lock()
	c.status = TunnelStatus{State: TunnelConnected, ConnectedAt: time.Now()}
	c.mu.Unlock()
	return nil
}

// Stop tears down the in-process iOS tunnel runner.
func (c *PacketTunnelController) Stop(ctx context.Context) error {
	c.mu.Lock()
	c.status.State = TunnelDisconnecting
	c.mu.Unlock()

	var err error
	if c.runner != nil {
		err = c.runner.StopInProcess(ctx)
	}

	c.mu.Lock()
	c.status = TunnelStatus{State: TunnelDisconnected}
	c.mu.Unlock()
	return err
}
