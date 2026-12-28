//go:build windows

package keyring

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

const (
	credTypeGeneric          = 1
	credPersistLocalMachine  = 2
	errNotFoundWindows       = syscall.Errno(1168) // ERROR_NOT_FOUND
)

type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

var (
	modAdvapi32     = syscall.NewLazyDLL("advapi32.dll")
	procCredWriteW  = modAdvapi32.NewProc("CredWriteW")
	procCredReadW   = modAdvapi32.NewProc("CredReadW")
	procCredDeleteW = modAdvapi32.NewProc("CredDeleteW")
	procCredFree    = modAdvapi32.NewProc("CredFree")
)

type windowsStore struct{}

func newPlatformStore() Store { return windowsStore{} }

func targetName(service, account string) string {
	return service + ":" + account
}

func (windowsStore) Set(service, account, secret string) error {
	target, err := syscall.UTF16PtrFromString(targetName(service, account))
	if err != nil {
		return err
	}
	user, err := syscall.UTF16PtrFromString(account)
	if err != nil {
		return err
	}
	blob := []byte(secret)
	var blobPtr *byte
	if len(blob) > 0 {
		blobPtr = &blob[0]
	}

	cred := winCredential{
		Type:               credTypeGeneric,
		TargetName:         target,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     blobPtr,
		Persist:            credPersistLocalMachine,
		UserName:           user,
	}
	r1, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r1 == 0 {
		return fmt.Errorf("windows CredWriteW failed: %w", callErr)
	}
	return nil
}

func (windowsStore) Get(service, account string) (string, error) {
	target, err := syscall.UTF16PtrFromString(targetName(service, account))
	if err != nil {
		return "", err
	}
	var credPtr *winCredential
	r1, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(target)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&credPtr)),
	)
	if r1 == 0 {
		if errors.Is(callErr, errNotFoundWindows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("windows CredReadW failed: %w", callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))

	if credPtr.CredentialBlobSize == 0 || credPtr.CredentialBlob == nil {
		return "", nil
	}
	data := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
	return string(data), nil
}

func (windowsStore) Delete(service, account string) error {
	target, err := syscall.UTF16PtrFromString(targetName(service, account))
	if err != nil {
		return err
	}
	r1, _, callErr := procCredDeleteW.Call(
		uintptr(unsafe.Pointer(target)),
		uintptr(credTypeGeneric),
		0,
	)
	if r1 == 0 {
		if errors.Is(callErr, errNotFoundWindows) {
			return nil
		}
		return fmt.Errorf("windows CredDeleteW failed: %w", callErr)
	}
	return nil
}
