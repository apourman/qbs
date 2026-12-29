package data

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ownWindow is where qbs's own window is, or would be, as WSL sees it: in this user's own
// folder in Windows, beside the icon.
func ownWindow() (string, error) {
	local, err := localAppData()
	return filepath.Join(local, "qbs", "qbs-window.exe"), err
}

// OwnWindowRuns takes Windows to have the processor that qbs was built for, as WSL does.
func (Desktop) OwnWindowRuns() (processor string, ok bool) {
	return runtime.GOARCH, os.Getenv("WSL_DISTRO_NAME") != ""
}

// OwnWindow starts the installed window as the icon does, and as contracts/window-start.md
// describes. It takes only the names that an icon can open: the window hands them to the
// user's shell in WSL, and not every shell reads quotes alike.
func (Desktop) OwnWindow(folder string) bool {
	distribution := os.Getenv("WSL_DISTRO_NAME")
	if distribution == "" {
		return false
	}
	window, err := ownWindow()
	if err == nil {
		_, err = os.Stat(window)
	}
	program, problem := os.Executable()
	return errors.Join(err, problem) == nil && readable.MatchString(program) && readable.MatchString(folder) && started(window, distribution, program, folder)
}

// AddWindowIcon puts the window and its licences in Windows, and points the Start menu at it.
func (d Desktop) AddWindowIcon(program []byte, folder string) (string, error) {
	command, err := iconCommand(folder)
	if err != nil {
		return "", err
	}
	window, err := ownWindow()
	if err != nil {
		return "", err
	}
	if err := write(filepath.Join(filepath.Dir(window), "THIRD_PARTY_NOTICES.md"), d.Notices); err != nil {
		return "", err
	}
	if err := install(program, window); err != nil {
		return "", err
	}
	if window, err = said("wslpath", "-w", window); err != nil {
		return "", err
	}
	return startMenu, d.addToWindows(window, os.Getenv("WSL_DISTRO_NAME")+" "+command)
}

// install puts program in path, whose folder is there. Windows lets a program that runs be
// renamed but not replaced or deleted, so an earlier one makes way, and goes when it can:
// now, or the next time.
func install(program []byte, path string) error {
	file, err := os.CreateTemp(filepath.Dir(path), "qbs-window-*.new")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name()) // finds nothing once it is renamed
	_, err = file.Write(program)
	// WSL can be set to keep Linux's permissions on the files of Windows, and then starts only
	// what may be executed. Without them it may refuse this, and needs it for nothing.
	_ = file.Chmod(0o755)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	old := strings.TrimSuffix(file.Name(), ".new") + ".old"
	madeWay := os.Rename(path, old) == nil // or there is none
	if err := os.Rename(file.Name(), path); err != nil {
		if madeWay {
			err = errors.Join(err, os.Rename(old, path))
		}
		return err
	}
	// No name of a Windows user holds what Glob would take for a pattern.
	earlier, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "qbs-window-*.old"))
	for _, one := range earlier {
		_ = os.Remove(one)
	}
	return nil
}
