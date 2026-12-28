//go:build (!darwin && !windows && !linux) || android || ios

package autostart

func setPlatformEnabled(bool, string) error { return ErrUnsupported }
