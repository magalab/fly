//go:build !windows

package config

import "os/exec"

func hideWindow(*exec.Cmd) {}
