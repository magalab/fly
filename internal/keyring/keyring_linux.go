//go:build linux && !android

package keyring

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

type linuxStore struct{}

func newPlatformStore() Store { return linuxStore{} }

func (linuxStore) Set(service, account, secret string) error {
	cmd := exec.Command("secret-tool", "store", "--label", service+" ("+account+")", "service", service, "account", account)
	cmd.Stdin = strings.NewReader(secret)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("linux secret-tool store failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (linuxStore) Get(service, account string) (string, error) {
	cmd := exec.Command("secret-tool", "lookup", "service", service, "account", account)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.TrimSpace(stderr.String()) == "" && stdout.Len() == 0 {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("linux secret-tool lookup failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	val := strings.TrimSuffix(stdout.String(), "\n")
	if val == "" {
		return "", ErrNotFound
	}
	return val, nil
}

func (linuxStore) Delete(service, account string) error {
	cmd := exec.Command("secret-tool", "clear", "service", service, "account", account)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("linux secret-tool clear failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
