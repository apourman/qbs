//go:build windows

package data

import (
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/apourman/qbs/app/windows/page/domain"
)

// WSL reaches qbs through wsl.exe.
type WSL struct{}

var _ domain.Qbs = WSL{}

// Ask leaves wsl.exe running: it may hold the qbs it started, which goes on after the
// window is closed.
func (WSL) Ask(place domain.Place) (domain.Answer, error) {
	cmd := exec.Command("wsl.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: Command(place), CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "WSL_UTF8=1") // for what wsl.exe itself says
	output, errorOutput := &Tail{}, &Tail{}
	cmd.Stderr = errorOutput
	cmd.WaitDelay = 2 * time.Second // for what is left of its words once it has ended
	out, err := cmd.StdoutPipe()
	if err != nil {
		return domain.Answer{}, err
	}
	if err := cmd.Start(); err != nil {
		return domain.Answer{}, err
	}
	answer, err := Answer(out, output)
	if err != nil { // its output is at an end, so it is ending
		_ = cmd.Wait()
		return domain.Answer{}, Failure(output.String(), errorOutput.String())
	}
	go func() { _ = cmd.Wait() }() // lets go of it once it ends, which may be never
	return answer, nil
}
