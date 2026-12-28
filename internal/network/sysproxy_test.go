package network

import (
	"testing"
)

type fakeSysProxyDriver struct {
	current       []ServiceProxySnapshot
	appliedHost   string
	appliedPort   int
	restoredCount int
}

func (f *fakeSysProxyDriver) Snapshot() ([]ServiceProxySnapshot, error) {
	out := make([]ServiceProxySnapshot, len(f.current))
	copy(out, f.current)
	return out, nil
}

func (f *fakeSysProxyDriver) Apply(host string, port int, bypass []string) error {
	f.appliedHost = host
	f.appliedPort = port
	for i := range f.current {
		f.current[i].HTTP = ProxyEndpoint{Enabled: true, Host: host, Port: port}
		f.current[i].HTTPS = ProxyEndpoint{Enabled: true, Host: host, Port: port}
		f.current[i].SOCKS = ProxyEndpoint{Enabled: true, Host: host, Port: port}
		f.current[i].BypassDomains = bypass
	}
	return nil
}

func (f *fakeSysProxyDriver) Restore(snapshots []ServiceProxySnapshot) error {
	f.restoredCount++
	f.current = make([]ServiceProxySnapshot, len(snapshots))
	copy(f.current, snapshots)
	return nil
}

func TestSysProxyCrashRecoveryRestoresOriginalSettings(t *testing.T) {
	dir := t.TempDir()
	driver := &fakeSysProxyDriver{
		current: []ServiceProxySnapshot{
			{
				Service: "Wi-Fi",
				HTTP:    ProxyEndpoint{Enabled: false},
				HTTPS:   ProxyEndpoint{Enabled: false},
				SOCKS:   ProxyEndpoint{Enabled: false},
			},
		},
	}

	// Simulate Run 1: user enables Fly system proxy, then process is SIGKILL'd without calling Disable().
	mgr1 := NewSysProxyManagerWithDriver(dir, driver)
	if err := mgr1.Enable("127.0.0.1", 7890); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if !driver.current[0].HTTP.Enabled || driver.current[0].HTTP.Port != 7890 {
		t.Fatalf("expected Fly proxy applied, got %+v", driver.current[0])
	}

	// Calling Enable again (e.g. port change) must NOT clobber the original pre-Fly backup.
	if err := mgr1.Enable("127.0.0.1", 17890); err != nil {
		t.Fatalf("Enable port change: %v", err)
	}

	// Simulate Run 2 after crash: new manager starts up and runs RecoverIfDirty().
	mgr2 := NewSysProxyManagerWithDriver(dir, driver)
	recovered, err := mgr2.RecoverIfDirty()
	if err != nil {
		t.Fatalf("RecoverIfDirty: %v", err)
	}
	if !recovered {
		t.Fatal("expected dirty system proxy state to be recovered")
	}
	if driver.current[0].HTTP.Enabled || driver.current[0].HTTPS.Enabled || driver.current[0].SOCKS.Enabled {
		t.Fatalf("expected original disabled proxy settings restored, got %+v", driver.current[0])
	}

	// Calling RecoverIfDirty a second time should be a clean no-op.
	recovered2, err := mgr2.RecoverIfDirty()
	if err != nil || recovered2 {
		t.Fatalf("expected second RecoverIfDirty to be no-op, got recovered=%v err=%v", recovered2, err)
	}
}
