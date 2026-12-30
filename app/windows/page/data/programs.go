//go:build windows

package data

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/apourman/qbs/app/windows/page/domain"
)

// Programs reaches qbs by starting a program: qbs itself, or wsl.exe for one in WSL.
type Programs struct{}

var _ domain.Qbs = Programs{}

// Ask leaves the program running: it may be the qbs it started, or hold that one, which goes
// on after the window is closed.
func (Programs) Ask(place domain.Place) (domain.Answer, error) {
	cmd := program(place)
	output, errorOutput := &Tail{}, &Tail{}
	cmd.Stderr = errorOutput
	cmd.WaitDelay = 2 * time.Second // for what is left of its words once it has ended
	out, err := cmd.StdoutPipe()
	if err != nil {
		return domain.Answer{}, err
	}
	if err := cmd.Start(); err != nil {
		if place.Beside && errors.Is(err, fs.ErrNotExist) {
			return domain.Answer{}, fmt.Errorf("There is no qbs beside this window: %s is missing. Install qbs again.", place.Program)
		}
		return domain.Answer{}, fmt.Errorf("Windows did not start %s: %w", place.Qbs(), err)
	}
	answer, err := Answer(out, output)
	if err != nil { // its output is at an end, so it is ending
		_ = cmd.Wait()
		return domain.Answer{}, Failure(output.String(), errorOutput.String())
	}
	go func() { _ = cmd.Wait() }() // lets go of it once it ends, which may be never
	return answer, nil
}

// program is what asks the qbs at place. It gets no terminal, and nor does what it starts.
func program(place domain.Place) *exec.Cmd {
	if place.Beside {
		cmd := exec.Command(place.Program, "app", "--address", place.Folder)
		// Windows keeps the folder a program runs in from being deleted or renamed.
		cmd.Dir, _ = os.UserHomeDir()
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		return cmd
	}
	cmd := exec.Command("wsl.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: Command(place), CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "WSL_UTF8=1") // for what wsl.exe itself says
	return cmd
}
