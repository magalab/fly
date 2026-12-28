package android

import (
	"context"
	"testing"
)

type fakeNativeHost struct {
	startedPath string
	stopped     bool
	protectedFD int
}

func (f *fakeNativeHost) RequestPermissionAndStart(configPath string) error {
	f.startedPath = configPath
	return nil
}

func (f *fakeNativeHost) StopService() error {
	f.stopped = true
	return nil
}

func (f *fakeNativeHost) ProtectSocket(fd int) bool {
	f.protectedFD = fd
	return fd > 0
}

type fakeTunnelRunner struct {
	startedFD   int
	stopped     bool
	lastNetwork string
}

func (f *fakeTunnelRunner) StartWithTunFD(_ context.Context, cfg VPNConfig) error {
	f.startedFD = cfg.TunFD
	return nil
}

func (f *fakeTunnelRunner) Stop(context.Context) error {
	f.stopped = true
	return nil
}

func (f *fakeTunnelRunner) NotifyNetworkChanged(_ context.Context, networkType string) error {
	f.lastNetwork = networkType
	return nil
}

func TestVPNControllerLifecycleAndNetworkHandoff(t *testing.T) {
	host := &fakeNativeHost{}
	runner := &fakeTunnelRunner{}
	ctrl := NewVPNController(host, runner)

	var states []VPNState
	ctrl.Subscribe(func(st VPNStatus) {
		states = append(states, st.State)
	})

	if err := ctrl.RequestStart("/data/fly/active.yaml"); err != nil {
		t.Fatalf("RequestStart: %v", err)
	}
	if host.startedPath != "/data/fly/active.yaml" {
		t.Fatalf("unexpected startedPath: %q", host.startedPath)
	}

	ctx := context.Background()
	if err := ctrl.OnTunReady(ctx, VPNConfig{TunFD: 42, ConfigPath: "/data/fly/active.yaml"}); err != nil {
		t.Fatalf("OnTunReady: %v", err)
	}
	if runner.startedFD != 42 || ctrl.Status().State != VPNConnected {
		t.Fatalf("expected connected with fd=42, got runner=%d state=%s", runner.startedFD, ctrl.Status().State)
	}

	if !ctrl.ProtectSocket(99) || host.protectedFD != 99 {
		t.Fatal("expected ProtectSocket(99) to delegate to native host")
	}

	if err := ctrl.OnNetworkChanged(ctx, "cellular-5g"); err != nil {
		t.Fatalf("OnNetworkChanged: %v", err)
	}
	if runner.lastNetwork != "cellular-5g" || ctrl.Status().State != VPNConnected {
		t.Fatalf("expected reconnected on cellular-5g, got %+v", ctrl.Status())
	}

	if err := ctrl.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !host.stopped || !runner.stopped || ctrl.Status().State != VPNStopped {
		t.Fatalf("expected clean stop, got host=%v runner=%v state=%s", host.stopped, runner.stopped, ctrl.Status().State)
	}
	if len(states) < 5 {
		t.Fatalf("expected full state transition history, got %v", states)
	}
}
