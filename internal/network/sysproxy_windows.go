//go:build windows

package network

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

const (
	winInternetSettingsKey  = `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	internetOptionSettings  = 39
	internetOptionRefresh   = 37
)

var (
	modWininet            = syscall.NewLazyDLL("wininet.dll")
	procInternetSetOption = modWininet.NewProc("InternetSetOptionW")
)

type windowsDriver struct{}

func newPlatformDriver() Driver { return &windowsDriver{} }

func (d *windowsDriver) Snapshot() ([]ServiceProxySnapshot, error) {
	enabled := readWinRegDWORD("ProxyEnable") != 0
	server := readWinRegString("ProxyServer")
	override := readWinRegString("ProxyOverride")

	host, port := parseWinProxyServer(server)
	ep := ProxyEndpoint{Enabled: enabled, Host: host, Port: port}
	var bypass []string
	if override != "" {
		bypass = strings.Split(override, ";")
	}

	return []ServiceProxySnapshot{
		{
			Service:       "WindowsInternetSettings",
			HTTP:          ep,
			HTTPS:         ep,
			SOCKS:         ep,
			BypassDomains: bypass,
		},
	}, nil
}

func (d *windowsDriver) Apply(host string, port int, bypass []string) error {
	server := fmt.Sprintf("%s:%d", host, port)
	override := strings.Join(append(append([]string(nil), bypass...), "<local>"), ";")

	if err := writeWinReg("ProxyEnable", "REG_DWORD", "1"); err != nil {
		return err
	}
	if err := writeWinReg("ProxyServer", "REG_SZ", server); err != nil {
		return err
	}
	_ = writeWinReg("ProxyOverride", "REG_SZ", override)
	notifyWinInetChange()
	return nil
}

func (d *windowsDriver) Restore(snapshots []ServiceProxySnapshot) error {
	if len(snapshots) == 0 {
		_ = writeWinReg("ProxyEnable", "REG_DWORD", "0")
		notifyWinInetChange()
		return nil
	}
	snap := snapshots[0]
	if snap.HTTP.Enabled && snap.HTTP.Host != "" && snap.HTTP.Port > 0 {
		_ = writeWinReg("ProxyServer", "REG_SZ", fmt.Sprintf("%s:%d", snap.HTTP.Host, snap.HTTP.Port))
		if err := writeWinReg("ProxyEnable", "REG_DWORD", "1"); err != nil {
			return err
		}
	} else {
		if err := writeWinReg("ProxyEnable", "REG_DWORD", "0"); err != nil {
			return err
		}
	}
	if len(snap.BypassDomains) > 0 {
		_ = writeWinReg("ProxyOverride", "REG_SZ", strings.Join(snap.BypassDomains, ";"))
	}
	notifyWinInetChange()
	return nil
}

const createNoWindow = 0x08000000

func hideWinCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

func writeWinReg(name, typ, value string) error {
	cmd := exec.Command("reg", "add", winInternetSettingsKey, "/v", name, "/t", typ, "/d", value, "/f")
	hideWinCmd(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("reg add %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func readWinRegString(name string) string {
	cmd := exec.Command("reg", "query", winInternetSettingsKey, "/v", name)
	hideWinCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, name) {
			fields := strings.Fields(line)
			if len(fields) >= 3 {
				return strings.Join(fields[2:], " ")
			}
		}
	}
	return ""
}

func readWinRegDWORD(name string) int {
	val := readWinRegString(name)
	if val == "" {
		return 0
	}
	v, err := strconv.ParseInt(val, 0, 64)
	if err != nil {
		return 0
	}
	return int(v)
}

func parseWinProxyServer(s string) (string, int) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", 0
	}
	// Handle simple "host:port" or "http=host:port;..."
	if strings.Contains(s, "=") {
		for _, part := range strings.Split(s, ";") {
			if strings.HasPrefix(strings.ToLower(part), "http=") {
				s = strings.TrimPrefix(part, part[:5])
				break
			}
		}
	}
	idx := strings.LastIndex(s, ":")
	if idx < 0 {
		return s, 0
	}
	p, _ := strconv.Atoi(s[idx+1:])
	return s[:idx], p
}

func notifyWinInetChange() {
	_, _, _ = procInternetSetOption.Call(0, internetOptionSettings, 0, 0)
	_, _, _ = procInternetSetOption.Call(0, internetOptionRefresh, 0, 0)
}
