//go:build android

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/engine/mihomo"
	"github.com/magalab/fly/internal/keyring"
	"github.com/magalab/fly/modules/flyvpn"
)

type androidKeyringBridge struct {
	vpn flyvpn.VPN
}

func (b androidKeyringBridge) Set(service, account, secret string) error {
	return b.vpn.SaveSecret(service+":"+account, secret)
}

func (b androidKeyringBridge) Get(service, account string) (string, error) {
	v, err := b.vpn.LoadSecret(service + ":" + account)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (b androidKeyringBridge) Delete(service, account string) error {
	return b.vpn.DeleteSecret(service + ":" + account)
}

type androidVPNEngine struct {
	*mihomo.SubprocessAdapter
	vpn flyvpn.VPN
}

func (e *androidVPNEngine) Start(ctx context.Context, cfg adapter.EngineConfig) error {
	if e.vpn == nil {
		return fmt.Errorf("android VPN bridge is not initialized")
	}
	tunFD, err := e.vpn.StartTunnel(9000)
	if err != nil {
		return fmt.Errorf("start Android VPN: %w", err)
	}
	cfg.TunFD = int(tunFD)
	if err := e.SubprocessAdapter.Start(ctx, cfg); err != nil {
		_ = e.vpn.StopTunnel()
		return err
	}
	return nil
}

func (e *androidVPNEngine) Stop(ctx context.Context) error {
	err := e.SubprocessAdapter.Stop(ctx)
	if e.vpn != nil {
		if stopErr := e.vpn.StopTunnel(); stopErr != nil && err == nil {
			err = stopErr
		}
	}
	return err
}

func initMobilePlatform() (
	dataDir string,
	mihomoBin string,
	engine adapter.Engine,
	scanQR func() (string, error),
	installAPK func(string) error,
	listApps func() (string, error),
	setBypassApps func(string) error,
) {
	vpn, err := flyvpn.NewVPN()
	if err != nil {
		log.Printf("flyvpn init warning: %v", err)
	}

	if vpn != nil {
		keyring.RegisterAndroidBridge(androidKeyringBridge{vpn: vpn})
		if dir, err := vpn.DataDir(); err == nil && dir != "" {
			dataDir = filepath.Join(dir, "fly")
		}
		if libDir, err := vpn.NativeLibDir(); err == nil && libDir != "" {
			candidate := filepath.Join(libDir, "libmihomo.so")
			if _, statErr := os.Stat(candidate); statErr == nil {
				mihomoBin = candidate
			} else {
				log.Printf("libmihomo.so not found at %s: %v", candidate, statErr)
			}
		}
		scanQR = vpn.ScanQRCode
		installAPK = vpn.InstallAPK
		listApps = vpn.ListInstalledApps
		setBypassApps = vpn.SetBypassApps
	}

	if dataDir == "" {
		dataDir = filepath.Join(os.TempDir(), "fly-mobile")
	}

	sub := mihomo.NewSubprocessAdapter(
		mihomo.WithLogHandler(func(line string) {
			log.Printf("[mihomo] %s", line)
		}),
		mihomo.WithUnexpectedExitHandler(func(err error) {
			log.Printf("[mihomo] exited unexpectedly: %v", err)
			if vpn != nil {
				_ = vpn.StopTunnel()
			}
		}),
	)

	return dataDir, mihomoBin, &androidVPNEngine{
		SubprocessAdapter: sub,
		vpn:               vpn,
	}, scanQR, installAPK, listApps, setBypassApps
}
