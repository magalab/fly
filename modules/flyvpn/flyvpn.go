// Package flyvpn is a MyGo native module that bridges Go with Android's
// VpnService and native library directory (libmihomo.so).
package flyvpn

// VPN manages the Android VpnService lifecycle and exposes app directories.
//
//mygo:native
type VPN interface {
	// NativeLibDir returns applicationInfo.nativeLibraryDir where libmihomo.so is extracted.
	NativeLibDir() (string, error)
	// DataDir returns context.filesDir.absolutePath for persistent app data.
	DataDir() (string, error)
	// StartTunnel ensures VPN permission, starts FlyVpnService, and returns the TUN fd (>0).
	StartTunnel(mtu int32) (int32, error)
	// StopTunnel stops FlyVpnService and closes the TUN interface.
	StopTunnel() error
	// IsRunning reports whether FlyVpnService currently holds an active TUN interface.
	IsRunning() (bool, error)
	// ScanQRCode launches the native camera QR scanner and returns the decoded text (empty if cancelled).
	ScanQRCode() (string, error)
	// InstallAPK launches Android's package installer for a downloaded APK file.
	InstallAPK(apkPath string) error
	// SaveSecret encrypts and stores a secret in Android Keystore-backed preferences.
	SaveSecret(key, value string) error
	// LoadSecret decrypts and returns a secret (empty string if not found).
	LoadSecret(key string) (string, error)
	// DeleteSecret removes a stored secret.
	DeleteSecret(key string) error
	// SetBypassApps persists comma-separated Android package names to exclude from the VPN tunnel.
	SetBypassApps(packagesCSV string) error
	// ListInstalledApps returns a JSON array of launchable installed apps [{"package":"...","label":"..."}].
	ListInstalledApps() (string, error)
}
