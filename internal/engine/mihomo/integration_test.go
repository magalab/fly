package mihomo

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/magalab/fly/internal/engine/adapter"
)

func TestSubprocessAdapterRealMihomoLifecycle(t *testing.T) {
	rootDir, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve root dir: %v", err)
	}
	binPath := filepath.Join(rootDir, "bin", "mihomo")
	if _, err := os.Stat(binPath); err != nil {
		t.Skipf("skipping real mihomo integration test (%s not found)", binPath)
	}

	cfgPath := filepath.Join(rootDir, "resources", "defaults", "sample-clash.yaml")
	workDir := t.TempDir()

	a := NewSubprocessAdapter()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := a.Start(ctx, adapter.EngineConfig{
		BinaryPath: binPath,
		WorkDir:    workDir,
		ConfigPath: cfgPath,
		MixedPort:  27890,
	}); err != nil {
		t.Fatalf("Start real mihomo failed: %v\nlogs:\n%v", err, a.Logs())
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		if err := a.Stop(stopCtx); err != nil {
			t.Errorf("Stop real mihomo failed: %v", err)
		}
	}()

	st := a.Status()
	if st.State != adapter.StateRunning {
		t.Fatalf("expected state running, got %s", st.State)
	}
	if st.Version == "" || st.PID <= 0 {
		t.Fatalf("expected non-empty version and PID, got %+v", st)
	}

	groups, err := a.GetGroups(ctx)
	if err != nil {
		t.Fatalf("GetGroups failed: %v", err)
	}
	foundProxyGroup := false
	for _, g := range groups {
		if g.Name == "PROXY" {
			foundProxyGroup = true
			break
		}
	}
	if !foundProxyGroup {
		t.Fatalf("expected PROXY group in %+v", groups)
	}

	if err := a.SelectProxy(ctx, "PROXY", "DIRECT"); err != nil {
		t.Fatalf("SelectProxy failed: %v", err)
	}

	if err := a.Reload(ctx, cfgPath); err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
}
