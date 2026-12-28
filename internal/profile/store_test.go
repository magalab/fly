package profile

import (
	"os"
	"testing"

	"github.com/magalab/fly/internal/config"
)

func TestStoreCRUDAndPersistence(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	raw := []byte("mixed-port: 7890\nmode: rule\nrules:\n  - MATCH,DIRECT\n")
	p1, err := st.Add("测试配置", config.ProfileLocal, "/tmp/test.yaml", raw, nil)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if st.ActiveID() != p1.ID {
		t.Fatalf("expected active ID %s, got %s", p1.ID, st.ActiveID())
	}

	p2, err := st.Add("机场订阅", config.ProfileRemote, "https://example.com/sub", raw, map[string]string{"traffic_summary": "已用 1.0 GB / 100.0 GB"})
	if err != nil {
		t.Fatalf("Add p2: %v", err)
	}
	if err := st.SetActive(p2.ID); err != nil {
		t.Fatalf("SetActive: %v", err)
	}

	// Re-open from disk to verify persistence.
	st2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reopen NewStore: %v", err)
	}
	if st2.ActiveID() != p2.ID {
		t.Fatalf("persisted active ID = %s, want %s", st2.ActiveID(), p2.ID)
	}
	if got := len(st2.List()); got != 2 {
		t.Fatalf("persisted profiles len = %d, want 2", got)
	}

	if err := st2.Delete(p2.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if st2.ActiveID() != p1.ID {
		t.Fatalf("expected fallback active ID %s, got %s", p1.ID, st2.ActiveID())
	}
	if _, err := os.Stat(st2.RawConfigPath(p2.ID)); !os.IsNotExist(err) {
		t.Fatalf("expected deleted YAML file to be removed")
	}

	// Verify structured Override persistence and merged YAML rendering without mutating RawConfig.
	allowLan := true
	if _, err := st2.UpdateOverride(p1.ID, config.Override{
		Mode:         "global",
		AllowLan:     &allowLan,
		PrependRules: []string{"DOMAIN,fly.lury.tech,DIRECT"},
	}); err != nil {
		t.Fatalf("UpdateOverride: %v", err)
	}
	merged, err := st2.RenderMergedYAML(p1.ID)
	if err != nil {
		t.Fatalf("RenderMergedYAML: %v", err)
	}
	if string(merged) == string(raw) {
		t.Fatal("expected merged YAML to include UserOverride changes")
	}

	renamed, err := st2.Rename(p1.ID, "主力节点组")
	if err != nil || renamed.Name != "主力节点组" {
		t.Fatalf("Rename failed: renamed=%+v err=%v", renamed, err)
	}
}
