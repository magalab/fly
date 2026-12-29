//go:build !android

package main

import (
	"os"
	"path/filepath"

	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/engine/mihomo"
)

func initMobilePlatform() (
	dataDir string,
	mihomoBin string,
	engine adapter.Engine,
	scanQR func() (string, error),
	installAPK func(string) error,
	listApps func() (string, error),
	setBypassApps func(string) error,
) {
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		dataDir = filepath.Join(cfgDir, "Fly")
	} else {
		dataDir = filepath.Join(os.TempDir(), "fly-mobile")
	}
	return dataDir, "", mihomo.NewSubprocessAdapter(), nil, nil, nil, nil
}
