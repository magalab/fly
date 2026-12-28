package network

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrUnsupported is returned on platforms where system proxy automation is not yet implemented.
var ErrUnsupported = errors.New("system proxy is not supported on this platform yet")

// ProxyEndpoint represents one OS proxy channel (HTTP, HTTPS, or SOCKS).
type ProxyEndpoint struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
}

// ServiceProxySnapshot records the pre-Fly proxy configuration for one OS network service.
type ServiceProxySnapshot struct {
	Service       string        `json:"service"`
	HTTP          ProxyEndpoint `json:"http"`
	HTTPS         ProxyEndpoint `json:"https"`
	SOCKS         ProxyEndpoint `json:"socks"`
	BypassDomains []string      `json:"bypass_domains,omitempty"`
}

// BackupState is persisted to disk while Fly controls the system proxy so that
// a crash, SIGKILL, or unexpected kernel exit can always be recovered cleanly.
type BackupState struct {
	EnabledAt time.Time              `json:"enabled_at"`
	FlyHost   string                 `json:"fly_host"`
	FlyPort   int                    `json:"fly_port"`
	Services  []ServiceProxySnapshot `json:"services"`
}

// Driver abstracts OS-specific system proxy operations for testability and cross-platform support.
type Driver interface {
	Snapshot() ([]ServiceProxySnapshot, error)
	Apply(host string, port int, bypass []string) error
	Restore(snapshots []ServiceProxySnapshot) error
}

// DefaultBypassDomains lists local/private destinations that should bypass the system proxy.
var DefaultBypassDomains = []string{
	"127.0.0.1",
	"localhost",
	"*.local",
	"169.254.0.0/16",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"::1",
}

// SysProxyManager coordinates enabling, disabling, and crash-recovery of OS system proxy settings.
type SysProxyManager struct {
	mu         sync.Mutex
	driver     Driver
	backupFile string
	enabled    bool
}

// NewSysProxyManager constructs a manager backed by the current OS driver.
func NewSysProxyManager(stateDir string) *SysProxyManager {
	return NewSysProxyManagerWithDriver(stateDir, newPlatformDriver())
}

// NewSysProxyManagerWithDriver constructs a manager with a custom Driver (used in unit tests).
func NewSysProxyManagerWithDriver(stateDir string, driver Driver) *SysProxyManager {
	return &SysProxyManager{
		driver:     driver,
		backupFile: filepath.Join(stateDir, "sysproxy-backup.json"),
	}
}

// Enabled reports whether Fly currently believes it has enabled the system proxy.
func (m *SysProxyManager) Enabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.enabled
}

// RecoverIfDirty checks whether a previous run crashed while system proxy was active,
// restores the saved original OS settings, and clears the dirty backup file.
func (m *SysProxyManager) RecoverIfDirty() (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	backup, err := m.readBackupLocked()
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}

	if err := m.driver.Restore(backup.Services); err != nil {
		return false, fmt.Errorf("restore dirty system proxy: %w", err)
	}
	_ = os.Remove(m.backupFile)
	m.enabled = false
	return true, nil
}

// Enable snapshots the pre-Fly OS proxy state (if not already backed up) and applies host:port.
func (m *SysProxyManager) Enable(host string, port int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(m.backupFile), 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}

	// Only snapshot if there is no existing pre-Fly backup on disk; otherwise we
	// would overwrite the user's real pre-Fly settings with Fly's own proxy!
	if _, err := os.Stat(m.backupFile); os.IsNotExist(err) {
		snaps, err := m.driver.Snapshot()
		if err != nil {
			return fmt.Errorf("snapshot system proxy: %w", err)
		}
		backup := BackupState{
			EnabledAt: time.Now(),
			FlyHost:   host,
			FlyPort:   port,
			Services:  snaps,
		}
		if err := m.writeBackupLocked(backup); err != nil {
			return err
		}
	}

	if err := m.driver.Apply(host, port, DefaultBypassDomains); err != nil {
		return fmt.Errorf("apply system proxy: %w", err)
	}
	m.enabled = true
	return nil
}

// Disable restores the pre-Fly OS proxy settings and removes the backup file.
func (m *SysProxyManager) Disable() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	backup, err := m.readBackupLocked()
	if err != nil {
		if os.IsNotExist(err) {
			m.enabled = false
			return nil
		}
		return err
	}

	if err := m.driver.Restore(backup.Services); err != nil {
		return fmt.Errorf("restore system proxy: %w", err)
	}
	_ = os.Remove(m.backupFile)
	m.enabled = false
	return nil
}

func (m *SysProxyManager) writeBackupLocked(b BackupState) error {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal sysproxy backup: %w", err)
	}
	tmp := m.backupFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write sysproxy backup: %w", err)
	}
	return os.Rename(tmp, m.backupFile)
}

func (m *SysProxyManager) readBackupLocked() (BackupState, error) {
	data, err := os.ReadFile(m.backupFile)
	if err != nil {
		return BackupState{}, err
	}
	var b BackupState
	if err := json.Unmarshal(data, &b); err != nil {
		return BackupState{}, fmt.Errorf("parse sysproxy backup: %w", err)
	}
	return b, nil
}
