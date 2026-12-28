package autostart

import "errors"

// ErrUnsupported is returned on platforms without desktop login-item support.
var ErrUnsupported = errors.New("autostart is not supported on this platform")

// SetEnabled configures Fly to start silently at user login without requiring admin privileges.
// exePath should be the absolute path to the Fly executable.
func SetEnabled(enable bool, exePath string) error {
	return setPlatformEnabled(enable, exePath)
}
