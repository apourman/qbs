package data

import (
	"os/exec"
	"syscall"
)

// noWindow is CREATE_NO_WINDOW: qbs in its own window has no console that cmd could share, so
// Windows would open one for it.
const noWindow = 0x08000000

func hide(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: noWindow} }
