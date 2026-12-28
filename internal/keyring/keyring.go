package keyring

import "errors"

// ErrNotFound is returned when the requested credential does not exist in the OS keyring.
var ErrNotFound = errors.New("credential not found")

// Store abstracts OS-native secret storage (macOS Keychain, Windows Credential Manager,
// Linux Secret Service) so sensitive credentials are never written to plain-text JSON.
type Store interface {
	Set(service, account, secret string) error
	Get(service, account string) (string, error)
	Delete(service, account string) error
}

// Default returns the current platform's native keyring implementation.
func Default() Store {
	return newPlatformStore()
}
