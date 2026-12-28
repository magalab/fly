//go:build (!darwin && !windows && !linux) || android || ios

package network

type unsupportedDriver struct{}

func newPlatformDriver() Driver {
	return &unsupportedDriver{}
}

func (unsupportedDriver) Snapshot() ([]ServiceProxySnapshot, error) { return nil, ErrUnsupported }
func (unsupportedDriver) Apply(string, int, []string) error         { return ErrUnsupported }
func (unsupportedDriver) Restore([]ServiceProxySnapshot) error      { return ErrUnsupported }
