//go:build windows

package autostart

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

const (
	winRunKey      = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	createNoWindow = 0x08000000
)

func setPlatformEnabled(enable bool, exePath string) error {
	var cmd *exec.Cmd
	if !enable {
		cmd = exec.Command("reg", "delete", winRunKey, "/v", "Fly", "/f")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		_, _ = cmd.CombinedOutput()
		return nil
	}
	cmdVal := fmt.Sprintf(`"%s" --silent`, exePath)
	cmd = exec.Command("reg", "add", winRunKey, "/v", "Fly", "/t", "REG_SZ", "/d", cmdVal, "/f")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("windows autostart reg add failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
