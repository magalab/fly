//go:build darwin && !ios

package network

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type darwinDriver struct{}

func newPlatformDriver() Driver {
	return &darwinDriver{}
}

func (d *darwinDriver) Snapshot() ([]ServiceProxySnapshot, error) {
	services, err := listActiveDarwinServices()
	if err != nil {
		return nil, err
	}
	snaps := make([]ServiceProxySnapshot, 0, len(services))
	for _, svc := range services {
		httpEP, _ := readDarwinProxy("-getwebproxy", svc)
		httpsEP, _ := readDarwinProxy("-getsecurewebproxy", svc)
		socksEP, _ := readDarwinProxy("-getsocksfirewallproxy", svc)
		bypass, _ := readDarwinBypass(svc)
		snaps = append(snaps, ServiceProxySnapshot{
			Service:       svc,
			HTTP:          httpEP,
			HTTPS:         httpsEP,
			SOCKS:         socksEP,
			BypassDomains: bypass,
		})
	}
	return snaps, nil
}

func (d *darwinDriver) Apply(host string, port int, bypass []string) error {
	services, err := listActiveDarwinServices()
	if err != nil {
		return err
	}
	if len(services) == 0 {
		return errors.New("no active macOS network services found")
	}

	portStr := strconv.Itoa(port)
	var errs []error
	for _, svc := range services {
		if err := runNetworkSetup("-setwebproxy", svc, host, portStr); err != nil {
			errs = append(errs, err)
		}
		if err := runNetworkSetup("-setsecurewebproxy", svc, host, portStr); err != nil {
			errs = append(errs, err)
		}
		if err := runNetworkSetup("-setsocksfirewallproxy", svc, host, portStr); err != nil {
			errs = append(errs, err)
		}
		if err := runNetworkSetup("-setwebproxystate", svc, "on"); err != nil {
			errs = append(errs, err)
		}
		if err := runNetworkSetup("-setsecurewebproxystate", svc, "on"); err != nil {
			errs = append(errs, err)
		}
		if err := runNetworkSetup("-setsocksfirewallproxystate", svc, "on"); err != nil {
			errs = append(errs, err)
		}
		if len(bypass) > 0 {
			args := append([]string{"-setproxybypassdomains", svc}, bypass...)
			_ = runNetworkSetup(args...)
		}
	}
	return errors.Join(errs...)
}

func (d *darwinDriver) Restore(snapshots []ServiceProxySnapshot) error {
	var errs []error
	for _, snap := range snapshots {
		svc := snap.Service
		if snap.HTTP.Enabled && snap.HTTP.Host != "" && snap.HTTP.Port > 0 {
			_ = runNetworkSetup("-setwebproxy", svc, snap.HTTP.Host, strconv.Itoa(snap.HTTP.Port))
			if err := runNetworkSetup("-setwebproxystate", svc, "on"); err != nil {
				errs = append(errs, err)
			}
		} else {
			if err := runNetworkSetup("-setwebproxystate", svc, "off"); err != nil {
				errs = append(errs, err)
			}
		}

		if snap.HTTPS.Enabled && snap.HTTPS.Host != "" && snap.HTTPS.Port > 0 {
			_ = runNetworkSetup("-setsecurewebproxy", svc, snap.HTTPS.Host, strconv.Itoa(snap.HTTPS.Port))
			if err := runNetworkSetup("-setsecurewebproxystate", svc, "on"); err != nil {
				errs = append(errs, err)
			}
		} else {
			if err := runNetworkSetup("-setsecurewebproxystate", svc, "off"); err != nil {
				errs = append(errs, err)
			}
		}

		if snap.SOCKS.Enabled && snap.SOCKS.Host != "" && snap.SOCKS.Port > 0 {
			_ = runNetworkSetup("-setsocksfirewallproxy", svc, snap.SOCKS.Host, strconv.Itoa(snap.SOCKS.Port))
			if err := runNetworkSetup("-setsocksfirewallproxystate", svc, "on"); err != nil {
				errs = append(errs, err)
			}
		} else {
			if err := runNetworkSetup("-setsocksfirewallproxystate", svc, "off"); err != nil {
				errs = append(errs, err)
			}
		}

		if len(snap.BypassDomains) > 0 {
			args := append([]string{"-setproxybypassdomains", svc}, snap.BypassDomains...)
			_ = runNetworkSetup(args...)
		} else {
			_ = runNetworkSetup("-setproxybypassdomains", svc, "Empty")
		}
	}
	return errors.Join(errs...)
}

func listActiveDarwinServices() ([]string, error) {
	out, err := exec.Command("networksetup", "-listallnetworkservices").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("networksetup -listallnetworkservices: %w: %s", err, strings.TrimSpace(string(out)))
	}
	lines := strings.Split(string(out), "\n")
	services := make([]string, 0, len(lines))
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if i == 0 || line == "" || strings.HasPrefix(line, "*") {
			// Skip header line and disabled services (prefixed with "*")
			continue
		}
		services = append(services, line)
	}
	return services, nil
}

func readDarwinProxy(flag, service string) (ProxyEndpoint, error) {
	out, err := exec.Command("networksetup", flag, service).CombinedOutput()
	if err != nil {
		return ProxyEndpoint{}, err
	}
	var ep ProxyEndpoint
	for _, line := range strings.Split(string(out), "\n") {
		kv := strings.SplitN(line, ":", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.TrimSpace(kv[0])
		v := strings.TrimSpace(kv[1])
		switch k {
		case "Enabled":
			ep.Enabled = strings.EqualFold(v, "Yes")
		case "Server":
			ep.Host = v
		case "Port":
			ep.Port, _ = strconv.Atoi(v)
		}
	}
	return ep, nil
}

func readDarwinBypass(service string) ([]string, error) {
	out, err := exec.Command("networksetup", "-getproxybypassdomains", service).CombinedOutput()
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(out))
	if text == "" || strings.Contains(text, "There aren't any bypass domains") {
		return nil, nil
	}
	var domains []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			domains = append(domains, line)
		}
	}
	return domains, nil
}

func runNetworkSetup(args ...string) error {
	out, err := exec.Command("networksetup", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("networksetup %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
