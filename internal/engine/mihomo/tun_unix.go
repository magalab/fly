//go:build unix

package mihomo

import "syscall"

func dupFDForChild(fd int) (int, error) {
	return syscall.Dup(fd)
}
