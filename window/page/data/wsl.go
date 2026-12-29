//go:build windows

package data

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/apourman/qbs/window/page/domain"
)

// WSL reaches qbs through wsl.exe.
type WSL struct{}

var _ domain.Qbs = WSL{}

// Address leaves wsl.exe running: it may hold the qbs it started, which goes on after
// the window is closed.
func (WSL) Address(place domain.Place) (string, error) {
	cmd := exec.Command("wsl.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: Command(place), CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	return Answer(out)
}
