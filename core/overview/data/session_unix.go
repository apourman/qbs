//go:build unix

package data

import (
	"os/exec"
	"syscall"
)

// ownSession keeps cmd running when the terminal that it was started from closes.
func ownSession(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
