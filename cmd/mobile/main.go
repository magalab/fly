package main

import (
	"log"
	"path/filepath"
	"strings"

	"github.com/magalab/fly/internal/app"
	"github.com/magalab/fly/internal/profile"
	flyrt "github.com/magalab/fly/internal/runtime"
	"github.com/magalab/fly/internal/subscription"
	"github.com/magalab/fly/ui/mobile"
)

func main() {
	dataDir, mihomoBin, engine, scanQR, installAPK, listApps, setBypassApps := initMobilePlatform()
	workDir := filepath.Join(dataDir, "runtime")

	store, err := profile.NewStore(dataDir)
	if err != nil {
		log.Fatalf("init profile store: %v", err)
	}

	if setBypassApps != nil {
		if err := setBypassApps(strings.Join(store.Settings().BypassApps, ",")); err != nil {
			log.Printf("sync bypass apps warning: %v", err)
		}
	}

	mgr := flyrt.NewManager(engine)
	svc := app.NewService(store, subscription.NewFetcher(), mgr, nil, workDir, mihomoBin)

	uiApp := mobile.NewApp(svc, mobile.Options{
		ScanQR:        scanQR,
		InstallAPK:    installAPK,
		ListApps:      listApps,
		SetBypassApps: setBypassApps,
	})
	if err := uiApp.Run(); err != nil {
		log.Fatal(err)
	}
}
