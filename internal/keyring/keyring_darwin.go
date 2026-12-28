//go:build darwin && !ios

package keyring

import (
	"fmt"
	"os/exec"
	"strings"
)

type darwinStore struct{}

func newPlatformStore() Store { return darwinStore{} }

func (darwinStore) Set(service, account, secret string) error {
	// -U updates existing item if present.
	cmd := exec.Command("security", "add-generic-password", "-U", "-s", service, "-a", account, "-w", secret)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("macOS keychain set failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (darwinStore) Get(service, account string) (string, error) {
	cmd := exec.Command("security", "find-generic-password", "-s", service, "-a", account, "-w")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "could not be found") {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("macOS keychain get failed: %w: %s", err, msg)
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

func (darwinStore) Delete(service, account string) error {
	cmd := exec.Command("security", "delete-generic-password", "-s", service, "-a", account)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "could not be found") {
			return nil
		}
		return fmt.Errorf("macOS keychain delete failed: %w: %s", err, msg)
	}
	return nil
}
