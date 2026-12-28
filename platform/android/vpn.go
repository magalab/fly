package android

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// VPNState describes the lifecycle state of Android's VpnService tunnel.
type VPNState string

const (
	VPNStopped      VPNState = "stopped"
	VPNConnecting   VPNState = "connecting"
	VPNConnected    VPNState = "connected"
	VPNReconnecting VPNState = "reconnecting"
	VPNError        VPNState = "error"
)

// VPNConfig captures TUN parameters shared between Kotlin VpnService and Go core.
type VPNConfig struct {
	TunFD       int
	MTU         int
	AddressCIDR string // e.g. "172.19.0.1/30"
	DNS         string // e.g. "172.19.0.2"
	ConfigPath  string
}

// VPNStatus captures the live state of the Android VPN session.
type VPNStatus struct {
	State       VPNState
	TunFD       int
	NetworkType string
	ConnectedAt time.Time
	LastError   string
}

// NativeHost is implemented by the Kotlin Android host (FlyVpnService / FlyBridge).
type NativeHost interface {
	RequestPermissionAndStart(configPath string) error
	StopService() error
	ProtectSocket(fd int) bool
}

// TunnelRunner abstracts the embedded/managed Mihomo TUN runner bound to a tunFd.
type TunnelRunner interface {
	StartWithTunFD(ctx context.Context, cfg VPNConfig) error
	Stop(ctx context.Context) error
	NotifyNetworkChanged(ctx context.Context, networkType string) error
}

// VPNController coordinates Android VpnService lifecycle, tunFd handoff,
// socket protection, and Wi-Fi/cellular handoff reconnection.
type VPNController struct {
	mu          sync.RWMutex
	host        NativeHost
	runner      TunnelRunner
	status      VPNStatus
	activeCfg   VPNConfig
	subscribers map[int]func(VPNStatus)
	nextSubID   int
}

// NewVPNController creates an Android VPNController.
func NewVPNController(host NativeHost, runner TunnelRunner) *VPNController {
	return &VPNController{
		host:        host,
		runner:      runner,
		status:      VPNStatus{State: VPNStopped},
		subscribers: make(map[int]func(VPNStatus)),
	}
}

// Subscribe listens for VPN state changes.
func (c *VPNController) Subscribe(fn func(VPNStatus)) func() {
	c.mu.Lock()
	id := c.nextSubID
	c.nextSubID++
	c.subscribers[id] = fn
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		delete(c.subscribers, id)
		c.mu.Unlock()
	}
}

func (c *VPNController) notify() {
	st := c.Status()
	c.mu.RLock()
	subs := make([]func(VPNStatus), 0, len(c.subscribers))
	for _, fn := range c.subscribers {
		subs = append(subs, fn)
	}
	c.mu.RUnlock()
	for _, fn := range subs {
		fn(st)
	}
}

// Status returns a snapshot of the current VPN status.
func (c *VPNController) Status() VPNStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

// RequestStart asks the Kotlin host to obtain VpnService permission and start FlyVpnService.
func (c *VPNController) RequestStart(configPath string) error {
	c.mu.Lock()
	if c.host == nil {
		c.mu.Unlock()
		return errors.New("android native VPN host is not attached")
	}
	c.status = VPNStatus{State: VPNConnecting}
	c.mu.Unlock()
	c.notify()

	if err := c.host.RequestPermissionAndStart(configPath); err != nil {
		c.mu.Lock()
		c.status = VPNStatus{State: VPNError, LastError: err.Error()}
		c.mu.Unlock()
		c.notify()
		return err
	}
	return nil
}

// OnTunReady is invoked by Kotlin FlyVpnService once VpnService.Builder.establish()
// returns a valid TUN file descriptor (tunFd).
func (c *VPNController) OnTunReady(ctx context.Context, cfg VPNConfig) error {
	if cfg.TunFD <= 0 {
		return fmt.Errorf("invalid tunFd %d", cfg.TunFD)
	}
	if cfg.MTU <= 0 {
		cfg.MTU = 9000
	}

	c.mu.Lock()
	runner := c.runner
	c.activeCfg = cfg
	c.status = VPNStatus{State: VPNConnecting, TunFD: cfg.TunFD}
	c.mu.Unlock()
	c.notify()

	if runner == nil {
		return errors.New("tunnel runner is not configured")
	}
	if err := runner.StartWithTunFD(ctx, cfg); err != nil {
		c.mu.Lock()
		c.status = VPNStatus{State: VPNError, LastError: err.Error()}
		c.mu.Unlock()
		c.notify()
		return err
	}

	c.mu.Lock()
	c.status = VPNStatus{
		State:       VPNConnected,
		TunFD:       cfg.TunFD,
		ConnectedAt: time.Now(),
	}
	c.mu.Unlock()
	c.notify()
	return nil
}

// Stop tears down the Go tunnel runner and instructs Kotlin FlyVpnService to stop.
func (c *VPNController) Stop(ctx context.Context) error {
	c.mu.Lock()
	runner := c.runner
	host := c.host
	c.mu.Unlock()

	var firstErr error
	if runner != nil {
		if err := runner.Stop(ctx); err != nil {
			firstErr = err
		}
	}
	if host != nil {
		if err := host.StopService(); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	c.mu.Lock()
	c.status = VPNStatus{State: VPNStopped}
	c.activeCfg = VPNConfig{}
	c.mu.Unlock()
	c.notify()
	return firstErr
}

// OnNetworkChanged is called by Kotlin ConnectivityManager.NetworkCallback when the
// device switches between Wi-Fi and cellular networks.
func (c *VPNController) OnNetworkChanged(ctx context.Context, networkType string) error {
	c.mu.Lock()
	if c.status.State != VPNConnected {
		c.status.NetworkType = networkType
		c.mu.Unlock()
		return nil
	}
	runner := c.runner
	c.status.State = VPNReconnecting
	c.status.NetworkType = networkType
	c.mu.Unlock()
	c.notify()

	if runner != nil {
		if err := runner.NotifyNetworkChanged(ctx, networkType); err != nil {
			c.mu.Lock()
			c.status.State = VPNError
			c.status.LastError = err.Error()
			c.mu.Unlock()
			c.notify()
			return err
		}
	}

	c.mu.Lock()
	c.status.State = VPNConnected
	c.status.LastError = ""
	c.mu.Unlock()
	c.notify()
	return nil
}

// ProtectSocket forwards socket fd protection to Kotlin VpnService.protect(fd).
func (c *VPNController) ProtectSocket(fd int) bool {
	c.mu.RLock()
	host := c.host
	c.mu.RUnlock()
	if host == nil {
		return false
	}
	return host.ProtectSocket(fd)
}
