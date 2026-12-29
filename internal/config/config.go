package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ProfileType distinguishes remote subscriptions from local imported files.
type ProfileType string

const (
	ProfileRemote ProfileType = "remote"
	ProfileLocal  ProfileType = "local"
)

// Profile follows the three-layer config model:
// RawConfig (upstream YAML) + UserOverride (deterministic overrides) + Metadata.
type Profile struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Type            ProfileType       `json:"type"`
	Source          string            `json:"source"`
	RawConfig       []byte            `json:"-"`
	UserOverride    Override          `json:"user_override"`
	LastUpdated     time.Time         `json:"last_updated"`
	LastSyncVersion int64             `json:"last_sync_version"`
	Metadata        map[string]string `json:"metadata,omitempty"`
}

// Override defines deterministic, structured overrides merged onto RawConfig.
// RawConfig is never mutated in place.
type Override struct {
	MixedPort              *int           `json:"mixed_port,omitempty" yaml:"mixed-port,omitempty"`
	AllowLan               *bool          `json:"allow_lan,omitempty" yaml:"allow-lan,omitempty"`
	Mode                   string         `json:"mode,omitempty" yaml:"mode,omitempty"`
	LogLevel               string         `json:"log_level,omitempty" yaml:"log-level,omitempty"`
	ExternalController     *string        `json:"external_controller,omitempty" yaml:"external-controller,omitempty"`
	ExternalControllerUnix *string        `json:"external_controller_unix,omitempty" yaml:"external-controller-unix,omitempty"`
	Secret                 *string        `json:"secret,omitempty" yaml:"secret,omitempty"`
	DNS                    map[string]any `json:"dns,omitempty" yaml:"dns,omitempty"`
	TUN                    map[string]any `json:"tun,omitempty" yaml:"tun,omitempty"`
	PrependRules           []string       `json:"prepend_rules,omitempty" yaml:"prepend-rules,omitempty"`
	AppendRules            []string       `json:"append_rules,omitempty" yaml:"append-rules,omitempty"`
}

// Merge structurally merges Override onto rawYAML without text concatenation.
// Unknown upstream Clash/Mihomo keys are preserved intact.
func Merge(rawYAML []byte, ov Override) ([]byte, error) {
	if len(bytes.TrimSpace(rawYAML)) == 0 {
		return nil, errors.New("raw YAML config is empty")
	}

	doc := make(map[string]any)
	if err := yaml.Unmarshal(rawYAML, &doc); err != nil {
		return nil, fmt.Errorf("parse raw YAML: %w", err)
	}
	if doc == nil {
		doc = make(map[string]any)
	}

	if ov.MixedPort != nil {
		doc["mixed-port"] = *ov.MixedPort
	}
	if ov.AllowLan != nil {
		doc["allow-lan"] = *ov.AllowLan
	}
	if ov.Mode != "" {
		doc["mode"] = ov.Mode
	}
	if ov.LogLevel != "" {
		doc["log-level"] = ov.LogLevel
	}
	if ov.ExternalController != nil {
		doc["external-controller"] = *ov.ExternalController
	}
	if ov.ExternalControllerUnix != nil {
		if *ov.ExternalControllerUnix == "" {
			delete(doc, "external-controller-unix")
		} else {
			doc["external-controller-unix"] = *ov.ExternalControllerUnix
		}
	}
	if ov.Secret != nil {
		doc["secret"] = *ov.Secret
	}
	if len(ov.DNS) > 0 {
		doc["dns"] = mergeMap(toStringMap(doc["dns"]), ov.DNS)
	}
	if len(ov.TUN) > 0 {
		doc["tun"] = mergeMap(toStringMap(doc["tun"]), ov.TUN)
	}

	if len(ov.PrependRules) > 0 || len(ov.AppendRules) > 0 {
		existing := toStringSlice(doc["rules"])
		merged := make([]string, 0, len(ov.PrependRules)+len(existing)+len(ov.AppendRules))
		merged = append(merged, ov.PrependRules...)
		merged = append(merged, existing...)
		merged = append(merged, ov.AppendRules...)
		doc["rules"] = merged
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("encode merged YAML: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("close YAML encoder: %w", err)
	}
	return buf.Bytes(), nil
}

// ValidateWithMihomo runs `mihomo -t -d <workDir> -f <configPath>` to validate
// a rendered config using the actual kernel parser.
func ValidateWithMihomo(ctx context.Context, mihomoBin, workDir, configPath string) error {
	if strings.TrimSpace(mihomoBin) == "" {
		return errors.New("mihomo binary path is empty")
	}
	if strings.TrimSpace(configPath) == "" {
		return errors.New("config path is empty")
	}

	args := []string{"-t"}
	if workDir != "" {
		args = append(args, "-d", workDir)
	}
	args = append(args, "-f", configPath)

	cmd := exec.CommandContext(ctx, mihomoBin, args...)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return fmt.Errorf("mihomo config validation failed: %w", err)
		}
		return fmt.Errorf("mihomo config validation failed: %w: %s", err, msg)
	}
	return nil
}

func toStringMap(v any) map[string]any {
	res := make(map[string]any)
	switch m := v.(type) {
	case map[string]any:
		for k, val := range m {
			res[k] = val
		}
	case map[any]any:
		for k, val := range m {
			res[fmt.Sprint(k)] = val
		}
	}
	return res
}

func mergeMap(base, patch map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(patch))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range patch {
		out[k] = v
	}
	return out
}

func toStringSlice(v any) []string {
	switch s := v.(type) {
	case []string:
		return append([]string(nil), s...)
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			out = append(out, fmt.Sprint(item))
		}
		return out
	default:
		return nil
	}
}
