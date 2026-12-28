package ios

import (
	"context"
	"testing"

	"gopkg.in/yaml.v3"
)

type fakeEmbeddedRunner struct {
	started    bool
	lastConfig []byte
	lastFD     int
}

func (f *fakeEmbeddedRunner) StartInProcess(_ context.Context, configYAML []byte, tunFD int) error {
	f.started = true
	f.lastConfig = configYAML
	f.lastFD = tunFD
	return nil
}

func (f *fakeEmbeddedRunner) StopInProcess(context.Context) error {
	f.started = false
	return nil
}

func TestPrepareExtensionConfigEnforcesMemorySafeSettings(t *testing.T) {
	raw := []byte(`
mixed-port: 7890
external-controller: 127.0.0.1:9090
geo-auto-update: true
mode: rule
rules:
  - MATCH,DIRECT
`)

	out, err := PrepareExtensionConfig(raw, ExtensionOptions{MTU: 1500})
	if err != nil {
		t.Fatalf("PrepareExtensionConfig: %v", err)
	}

	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatalf("unmarshal sanitized YAML: %v", err)
	}

	if doc["geodata-loader"] != "memconservative" {
		t.Fatalf("expected memconservative geodata-loader, got %v", doc["geodata-loader"])
	}
	if doc["geo-auto-update"] != false {
		t.Fatalf("expected geo-auto-update=false, got %v", doc["geo-auto-update"])
	}
	if doc["external-controller"] != "" {
		t.Fatalf("expected external-controller disabled, got %v", doc["external-controller"])
	}
	tunMap, ok := doc["tun"].(map[string]any)
	if !ok || tunMap["enable"] != true || tunMap["stack"] != "gvisor" {
		t.Fatalf("expected gvisor TUN enabled, got %v", doc["tun"])
	}
}

func TestPacketTunnelControllerLifecycle(t *testing.T) {
	runner := &fakeEmbeddedRunner{}
	ctrl := NewPacketTunnelController(runner)

	ctx := context.Background()
	raw := []byte("mode: rule\nrules:\n  - MATCH,DIRECT\n")

	if err := ctrl.Start(ctx, raw, 17, ExtensionOptions{}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !runner.started || runner.lastFD != 17 || ctrl.Status().State != TunnelConnected {
		t.Fatalf("unexpected connected state: runner=%v fd=%d status=%+v", runner.started, runner.lastFD, ctrl.Status())
	}

	if err := ctrl.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if runner.started || ctrl.Status().State != TunnelDisconnected {
		t.Fatalf("expected disconnected state, got runner=%v status=%+v", runner.started, ctrl.Status())
	}
}
