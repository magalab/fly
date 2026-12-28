//go:build windows

package autostart

import (
	"fmt"
	"os/exec"
	"strings"
)

const winRunKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func setPlatformEnabled(enable bool, exePath string) error {
	if !enable {
		_, _ = exec.Command("reg", "delete", winRunKey, "/v", "Fly", "/f").CombinedOutput()
		return nil
	}
	cmdVal := fmt.Sprintf(`"%s" --silent`, exePath)
	out, err := exec.Command("reg", "add", winRunKey, "/v", "Fly", "/t", "REG_SZ", "/d", cmdVal, "/f").CombinedOutput()
	if err != nil {
		return fmt.Errorf("windows autostart reg add failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
