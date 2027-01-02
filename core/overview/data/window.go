package data

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	overview "github.com/apourman/qbs/core/overview/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// ownWindow is where qbs's own window is, or would be, as WSL sees it: in this user's own
// folder in Windows, beside the icon.
func ownWindow() (string, error) {
	local, err := localAppData()
	return filepath.Join(local, "qbs", "qbs-window.exe"), err
}

// installedWindow is where the window that belongs to this qbs is, or would be: on Windows
// beside this program, and in WSL where ownWindow says.
func installedWindow() (string, error) {
	if runtime.GOOS != "windows" {
		return ownWindow()
	}
	program, err := os.Executable()
	return filepath.Join(filepath.Dir(program), "qbs-window.exe"), err
}

// versionNote is the file beside window that says which release it came from, as the line
// "<version> <SHA-256 of the window>". The checksum keeps the line from counting for another
// file, such as the one an older qbs puts there without a line. Every later qbs reads it,
// one of another Ubuntu too, so the line stays as it is.
func versionNote(window string) string {
	return filepath.Join(filepath.Dir(window), "qbs-window.version")
}

// InstalledWindow reads the window that qbs app --icon installed. Asking Windows where this
// user's programs are takes a moment, so it asks until it has an answer, and then no more.
type InstalledWindow struct {
	mu   sync.Mutex
	path string
}

func (w *InstalledWindow) where() (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.path != "" {
		return w.path, nil
	}
	path, err := installedWindow()
	if err == nil {
		w.path = path
	}
	return path, err
}

// Read returns the window that is there, with its version when the note is about that file. On
// Windows itself a qbs without one was not installed there, and has none to speak of.
func (w *InstalledWindow) Read() (overview.Window, bool, error) {
	if _, here := (Desktop{}).OwnWindowRuns(); !here {
		return overview.Window{}, false, nil
	}
	path, err := w.where()
	if err != nil {
		return overview.Window{}, true, err
	}
	program, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return overview.Window{}, runtime.GOOS != "windows", nil
	}
	if err != nil {
		// Something is there, which is more than a Windows that says nothing tells.
		return overview.Window{Installed: true}, true, err
	}
	window := overview.Window{Installed: true}
	// A note that cannot be read says nothing, like none.
	note, _ := os.ReadFile(versionNote(path))
	if version, sum, ok := strings.Cut(strings.TrimSpace(string(note)), " "); ok && sum == fmt.Sprintf("%x", sha256.Sum256(program)) {
		window.Version = version
	}
	return window, true, nil
}

// OwnWindowRuns takes Windows to have the processor that qbs was built for.
func (Desktop) OwnWindowRuns() (processor string, ok bool) {
	return runtime.GOARCH, runtime.GOOS == "windows" || os.Getenv("WSL_DISTRO_NAME") != ""
}

// OwnWindow starts the installed window as the icon does, and as contracts/window-start.md
// describes: on Windows the one beside this program, and in WSL the one that AddWindowIcon
// put in Windows.
func (Desktop) OwnWindow(folder string) bool {
	program, err := os.Executable()
	if err != nil {
		return false
	}
	words := []string{folder}
	if runtime.GOOS != "windows" {
		distribution := os.Getenv("WSL_DISTRO_NAME")
		if distribution == "" {
			return false
		}
		words = []string{distribution, program, folder}
	}
	window, err := installedWindow()
	if err == nil {
		_, err = os.Stat(window)
	}
	return err == nil && started(window, words...)
}

// StartMenuIcon reads the icon that AddIcon and AddWindowIcon write from WSL.
func (Desktop) StartMenuIcon() (overview.Icon, bool, error) {
	if os.Getenv("WSL_DISTRO_NAME") == "" {
		return overview.Icon{}, false, nil
	}
	return iconCalled("qbs")
}

// AddWindowIcon puts the window and its licences in Windows, and points the Start menu at it.
func (d Desktop) AddWindowIcon(program []byte, version, folder string) (string, error) {
	command, err := iconCommand(folder)
	if err != nil {
		return "", err
	}
	// The window is in place also without its note. It counts as older then, so the app goes
	// on asking for the command that writes it.
	window, err := ownWindow()
	if err == nil {
		_, err = d.putWindow(window, program, version)
	}
	if err != nil {
		return "", err
	}
	if window, err = said("wslpath", "-w", window); err != nil {
		return "", err
	}
	return startMenu, d.addToWindows(window, os.Getenv("WSL_DISTRO_NAME")+" "+command)
}

// ReplaceWindow puts the window and its licences over an earlier one. Without
// its note the window counts as older, so this fails then, for another run to write it.
func (d Desktop) ReplaceWindow(program []byte, version string) error {
	window, err := installedWindow()
	if err != nil {
		return err
	}
	unnoted, err := d.putWindow(window, program, version)
	if unnoted != nil {
		return overview.UnnotedWindow{Why: unnoted}
	}
	return err
}

// putWindow puts program in window, a path, with the licences beside it, and writes down
// there that it is of release version. unnoted says why that could not be written.
func (d Desktop) putWindow(window string, program []byte, version string) (unnoted, err error) {
	if err = write(filepath.Join(filepath.Dir(window), "THIRD_PARTY_NOTICES.md"), d.Notices); err != nil {
		return nil, err
	}
	if err = shared.PutProgram(program, window, 0o755, nil); err != nil {
		return nil, err
	}
	return write(versionNote(window), fmt.Appendf(nil, "%s %x\n", version, sha256.Sum256(program))), nil
}
