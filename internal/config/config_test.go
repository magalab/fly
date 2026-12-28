package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestMergePreservesUpstreamAndAppliesOverrides(t *testing.T) {
	raw := []byte(`
mixed-port: 7890
allow-lan: false
mode: rule
custom-upstream-key: keep-me
dns:
  enable: true
  enhanced-mode: fake-ip
  nameserver:
    - 223.5.5.5
proxies:
  - name: HK-01
    type: ss
    server: 1.2.3.4
    port: 443
rules:
  - DOMAIN-SUFFIX,google.com,PROXY
  - MATCH,DIRECT
`)

	port := 17890
	allowLan := true
	secret := "ephemeral-secret"
	unixSock := "/tmp/fly-test.sock"
	emptyTCP := ""

	merged, err := Merge(raw, Override{
		MixedPort:              &port,
		AllowLan:               &allowLan,
		Mode:                   "global",
		ExternalController:     &emptyTCP,
		ExternalControllerUnix: &unixSock,
		Secret:                 &secret,
		DNS: map[string]any{
			"ipv6": false,
		},
		PrependRules: []string{"DOMAIN,api.fly.local,DIRECT"},
		AppendRules:  []string{"GEOIP,CN,DIRECT"},
	})
	if err != nil {
		t.Fatalf("Merge failed: %v", err)
	}

	var doc map[string]any
	if err := yaml.Unmarshal(merged, &doc); err != nil {
		t.Fatalf("unmarshal merged YAML: %v", err)
	}

	if got := doc["custom-upstream-key"]; got != "keep-me" {
		t.Fatalf("expected upstream key preserved, got %v", got)
	}
	if got := doc["mixed-port"]; got != 17890 {
		t.Fatalf("expected mixed-port 17890, got %v", got)
	}
	if got := doc["allow-lan"]; got != true {
		t.Fatalf("expected allow-lan true, got %v", got)
	}
	if got := doc["mode"]; got != "global" {
		t.Fatalf("expected mode global, got %v", got)
	}
	if got := doc["external-controller-unix"]; got != unixSock {
		t.Fatalf("expected unix socket %q, got %v", unixSock, got)
	}
	if got := doc["secret"]; got != secret {
		t.Fatalf("expected secret %q, got %v", secret, got)
	}

	dnsMap, ok := doc["dns"].(map[string]any)
	if !ok {
		t.Fatalf("expected dns map, got %T", doc["dns"])
	}
	if dnsMap["enhanced-mode"] != "fake-ip" {
		t.Fatalf("expected existing dns key preserved, got %v", dnsMap["enhanced-mode"])
	}
	if dnsMap["ipv6"] != false {
		t.Fatalf("expected patched dns key ipv6=false, got %v", dnsMap["ipv6"])
	}

	rules := toStringSlice(doc["rules"])
	wantRules := []string{
		"DOMAIN,api.fly.local,DIRECT",
		"DOMAIN-SUFFIX,google.com,PROXY",
		"MATCH,DIRECT",
		"GEOIP,CN,DIRECT",
	}
	if len(rules) != len(wantRules) {
		t.Fatalf("rules len = %d, want %d: %v", len(rules), len(wantRules), rules)
	}
	for i := range wantRules {
		if rules[i] != wantRules[i] {
			t.Fatalf("rules[%d] = %q, want %q", i, rules[i], wantRules[i])
		}
	}
}

func TestMergeRejectsEmptyAndInvalidYAML(t *testing.T) {
	if _, err := Merge(nil, Override{}); err == nil {
		t.Fatal("expected error for empty YAML")
	}
	if _, err := Merge([]byte(":\n  - [\nbad"), Override{}); err == nil {
		t.Fatal("expected error for malformed YAML")
	}
}
