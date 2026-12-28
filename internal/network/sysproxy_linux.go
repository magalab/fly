//go:build linux && !android

package network

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type linuxDriver struct{}

func newPlatformDriver() Driver { return &linuxDriver{} }

func (d *linuxDriver) Snapshot() ([]ServiceProxySnapshot, error) {
	if _, err := exec.LookPath("gsettings"); err != nil {
		return nil, fmt.Errorf("linux system proxy currently requires gsettings (GNOME/GTK desktop): %w", err)
	}
	mode := gsettingsGet("org.gnome.system.proxy", "mode")
	enabled := mode == "manual"
	httpHost := gsettingsGet("org.gnome.system.proxy.http", "host")
	httpPort, _ := strconv.Atoi(gsettingsGet("org.gnome.system.proxy.http", "port"))
	httpsHost := gsettingsGet("org.gnome.system.proxy.https", "host")
	httpsPort, _ := strconv.Atoi(gsettingsGet("org.gnome.system.proxy.https", "port"))
	socksHost := gsettingsGet("org.gnome.system.proxy.socks", "host")
	socksPort, _ := strconv.Atoi(gsettingsGet("org.gnome.system.proxy.socks", "port"))

	return []ServiceProxySnapshot{
		{
			Service: "GNOME",
			HTTP:    ProxyEndpoint{Enabled: enabled, Host: httpHost, Port: httpPort},
			HTTPS:   ProxyEndpoint{Enabled: enabled, Host: httpsHost, Port: httpsPort},
			SOCKS:   ProxyEndpoint{Enabled: enabled, Host: socksHost, Port: socksPort},
		},
	}, nil
}

func (d *linuxDriver) Apply(host string, port int, bypass []string) error {
	if _, err := exec.LookPath("gsettings"); err != nil {
		return fmt.Errorf("gsettings not found: %w", err)
	}
	portStr := strconv.Itoa(port)
	cmds := [][]string{
		{"set", "org.gnome.system.proxy.http", "host", host},
		{"set", "org.gnome.system.proxy.http", "port", portStr},
		{"set", "org.gnome.system.proxy.https", "host", host},
		{"set", "org.gnome.system.proxy.https", "port", portStr},
		{"set", "org.gnome.system.proxy.socks", "host", host},
		{"set", "org.gnome.system.proxy.socks", "port", portStr},
		{"set", "org.gnome.system.proxy", "mode", "manual"},
	}
	if len(bypass) > 0 {
		quoted := make([]string, len(bypass))
		for i, b := range bypass {
			quoted[i] = "'" + b + "'"
		}
		cmds = append(cmds, []string{"set", "org.gnome.system.proxy", "ignore-hosts", "[" + strings.Join(quoted, ", ") + "]"})
	}
	for _, args := range cmds {
		if out, err := exec.Command("gsettings", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("gsettings %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func (d *linuxDriver) Restore(snapshots []ServiceProxySnapshot) error {
	if _, err := exec.LookPath("gsettings"); err != nil {
		return nil
	}
	if len(snapshots) == 0 || !snapshots[0].HTTP.Enabled {
		_, _ = exec.Command("gsettings", "set", "org.gnome.system.proxy", "mode", "none").CombinedOutput()
		return nil
	}
	snap := snapshots[0]
	_, _ = exec.Command("gsettings", "set", "org.gnome.system.proxy.http", "host", snap.HTTP.Host).CombinedOutput()
	_, _ = exec.Command("gsettings", "set", "org.gnome.system.proxy.http", "port", strconv.Itoa(snap.HTTP.Port)).CombinedOutput()
	_, _ = exec.Command("gsettings", "set", "org.gnome.system.proxy.https", "host", snap.HTTPS.Host).CombinedOutput()
	_, _ = exec.Command("gsettings", "set", "org.gnome.system.proxy.https", "port", strconv.Itoa(snap.HTTPS.Port)).CombinedOutput()
	_, _ = exec.Command("gsettings", "set", "org.gnome.system.proxy.socks", "host", snap.SOCKS.Host).CombinedOutput()
	_, _ = exec.Command("gsettings", "set", "org.gnome.system.proxy.socks", "port", strconv.Itoa(snap.SOCKS.Port)).CombinedOutput()
	_, _ = exec.Command("gsettings", "set", "org.gnome.system.proxy", "mode", "manual").CombinedOutput()
	return nil
}

func gsettingsGet(schema, key string) string {
	out, err := exec.Command("gsettings", "get", schema, key).CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(string(out)), "'\"")
}
