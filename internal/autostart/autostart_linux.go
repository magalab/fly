//go:build linux && !android

package autostart

import (
	"fmt"
	"os"
	"path/filepath"
)

func setPlatformEnabled(enable bool, exePath string) error {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cfgDir, "autostart")
	desktopFile := filepath.Join(dir, "tech.lury.fly.desktop")

	if !enable {
		if err := os.Remove(desktopFile); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Fly
Exec=%s --silent
X-GNOME-Autostart-enabled=true
`, exePath)
	return os.WriteFile(desktopFile, []byte(content), 0o644)
}
