//go:build ios

package keyring

import (
	"errors"
	"sync"
)

// IOSBridge is registered by the Swift host (backed by iOS Keychain Services
// with App Group group.tech.lury.fly) during app startup.
type IOSBridge interface {
	Set(service, account, secret string) error
	Get(service, account string) (string, error)
	Delete(service, account string) error
}

var (
	iosBridgeMu sync.RWMutex
	iosBridge   IOSBridge
)

// RegisterIOSBridge installs the Swift-backed iOS Keychain implementation.
func RegisterIOSBridge(b IOSBridge) {
	iosBridgeMu.Lock()
	iosBridge = b
	iosBridgeMu.Unlock()
}

type iosStore struct{}

func newPlatformStore() Store { return iosStore{} }

func (iosStore) Set(service, account, secret string) error {
	iosBridgeMu.RLock()
	b := iosBridge
	iosBridgeMu.RUnlock()
	if b == nil {
		return errors.New("iOS keychain bridge not registered")
	}
	return b.Set(service, account, secret)
}

func (iosStore) Get(service, account string) (string, error) {
	iosBridgeMu.RLock()
	b := iosBridge
	iosBridgeMu.RUnlock()
	if b == nil {
		return "", ErrNotFound
	}
	return b.Get(service, account)
}

func (iosStore) Delete(service, account string) error {
	iosBridgeMu.RLock()
	b := iosBridge
	iosBridgeMu.RUnlock()
	if b == nil {
		return nil
	}
	return b.Delete(service, account)
}
