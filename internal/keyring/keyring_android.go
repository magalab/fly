//go:build android

package keyring

import (
	"errors"
	"sync"
)

// AndroidBridge is registered by the Kotlin host (backed by Android Keystore /
// EncryptedSharedPreferences) during app initialization.
type AndroidBridge interface {
	Set(service, account, secret string) error
	Get(service, account string) (string, error)
	Delete(service, account string) error
}

var (
	androidBridgeMu sync.RWMutex
	androidBridge   AndroidBridge
)

// RegisterAndroidBridge installs the Kotlin-backed Android Keystore implementation.
func RegisterAndroidBridge(b AndroidBridge) {
	androidBridgeMu.Lock()
	androidBridge = b
	androidBridgeMu.Unlock()
}

type androidStore struct{}

func newPlatformStore() Store { return androidStore{} }

func (androidStore) Set(service, account, secret string) error {
	androidBridgeMu.RLock()
	b := androidBridge
	androidBridgeMu.RUnlock()
	if b == nil {
		return errors.New("android keystore bridge not registered")
	}
	return b.Set(service, account, secret)
}

func (androidStore) Get(service, account string) (string, error) {
	androidBridgeMu.RLock()
	b := androidBridge
	androidBridgeMu.RUnlock()
	if b == nil {
		return "", ErrNotFound
	}
	return b.Get(service, account)
}

func (androidStore) Delete(service, account string) error {
	androidBridgeMu.RLock()
	b := androidBridge
	androidBridgeMu.RUnlock()
	if b == nil {
		return nil
	}
	return b.Delete(service, account)
}
