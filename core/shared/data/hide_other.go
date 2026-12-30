//go:build !windows

package data

import "os/exec"

func hide(*exec.Cmd) {}
