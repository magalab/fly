//go:build !unix

package mihomo

import "errors"

func dupFDForChild(int) (int, error) {
	return -1, errors.New("tun file descriptor inheritance is only supported on unix platforms")
}
