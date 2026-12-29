package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/magalab/fly/internal/app"
	"github.com/magalab/fly/internal/engine/mihomo"
	"github.com/magalab/fly/internal/network"
	"github.com/magalab/fly/internal/profile"
	flyrt "github.com/magalab/fly/internal/runtime"
	"github.com/magalab/fly/internal/subscription"
	"github.com/magalab/fly/ui/desktop"
)

func main() {
	silentFlag := flag.Bool("silent", false, "Start silently hidden in the menu bar / system tray")
	flag.Parse()

	wd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	dataDir := resolveDataDir(wd)
	workDir := filepath.Join(dataDir, "runtime")
	mihomoBin := resolveMihomoBin(wd)

	store, err := profile.NewStore(dataDir)
	if err != nil {
		log.Fatalf("init profile store: %v", err)
	}

	// Seed default sample Clash YAML on first launch so user can test immediately.
	for _, samplePath := range candidateSamplePaths(wd) {
		if sampleBytes, err := os.ReadFile(samplePath); err == nil {
			if err := store.EnsureDefault("默认示例配置", sampleBytes); err != nil {
				log.Printf("seed default profile: %v", err)
			}
			break
		}
	}

	sysProxy := network.NewSysProxyManager(dataDir)

	var uiApp *desktop.App
	var svc *app.Service

	engine := mihomo.NewSubprocessAdapter(
		mihomo.WithLogHandler(func(line string) {
			if uiApp != nil {
				uiApp.AppendLog(line)
			}
		}),
		mihomo.WithUnexpectedExitHandler(func(err error) {
			log.Printf("mihomo exited unexpectedly: %v", err)
			if svc != nil {
				svc.HandleUnexpectedKernelExit(err)
			}
		}),
	)

	mgr := flyrt.NewManager(engine)
	svc = app.NewService(store, subscription.NewFetcher(), mgr, sysProxy, workDir, mihomoBin)
	uiApp = desktop.NewApp(svc)
	uiApp.SetSilentStart(*silentFlag)

	if err := uiApp.Run(); err != nil {
		log.Fatal(err)
	}
}

func resolveDataDir(fallbackWD string) string {
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "Fly")
	}
	return filepath.Join(fallbackWD, "runtime-data")
}

func resolveMihomoBin(wd string) string {
	binName := "mihomo"
	if runtime.GOOS == "windows" {
		binName = "mihomo.exe"
	}
	if resDir, err := mygo.App.Path(mygo.PathResources); err == nil && resDir != "" {
		candidate := filepath.Join(resDir, binName)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return filepath.Join(wd, "bin", binName)
}

func candidateSamplePaths(wd string) []string {
	var paths []string
	if resDir, err := mygo.App.Path(mygo.PathResources); err == nil && resDir != "" {
		paths = append(paths, filepath.Join(resDir, "sample-clash.yaml"))
	}
	paths = append(paths, filepath.Join(wd, "resources", "defaults", "sample-clash.yaml"))
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		paths = append(paths,
			filepath.Join(exeDir, "sample-clash.yaml"),
			filepath.Join(exeDir, "..", "Resources", "sample-clash.yaml"),
		)
	}
	return paths
}
