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
)

// ownWindow is where qbs's own window is, or would be, as WSL sees it: in this user's own
// folder in Windows, beside the icon.
func ownWindow() (string, error) {
	local, err := localAppData()
	return filepath.Join(local, "qbs", "qbs-window.exe"), err
}

// versionNote is the file beside window that says which release it came from, as the line
// "<version> <SHA-256 of the window>". The checksum keeps the line from counting for another
// file, such as the one an older qbs puts there without a line. Every later qbs reads it,
// one of another Ubuntu too, so the line stays as it is.
func versionNote(window string) string {
	return filepath.Join(filepath.Dir(window), "qbs-window.version")
}

// InstalledWindow reads the window that AddWindowIcon installed. Asking Windows where this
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
	path, err := ownWindow()
	if err == nil {
		w.path = path
	}
	return path, err
}

// Read returns the window that is there, with its version when the note is about that file.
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
		return overview.Window{}, true, nil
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

// OwnWindowRuns takes Windows to have the processor that qbs was built for, as WSL does.
func (Desktop) OwnWindowRuns() (processor string, ok bool) {
	return runtime.GOARCH, os.Getenv("WSL_DISTRO_NAME") != ""
}

// OwnWindow starts the installed window as the icon does, and as contracts/window-start.md
// describes: on Windows the one beside this program, and in WSL the one that AddWindowIcon
// put in Windows.
func (Desktop) OwnWindow(folder string) bool {
	program, err := os.Executable()
	if err != nil {
		return false
	}
	distribution := os.Getenv("WSL_DISTRO_NAME")
	window, words := filepath.Join(filepath.Dir(program), "qbs-window.exe"), []string{folder}
	if runtime.GOOS != "windows" {
		if distribution == "" {
			return false
		}
		window, err = ownWindow()
		words = []string{distribution, program, folder}
	}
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

// ReplaceWindow puts the window and its licences in Windows, over an earlier one. Without
// its note the window counts as older, so this fails then, for another run to write it.
func (d Desktop) ReplaceWindow(program []byte, version string) error {
	window, err := ownWindow()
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
	if err = install(program, window); err != nil {
		return nil, err
	}
	return write(versionNote(window), fmt.Appendf(nil, "%s %x\n", version, sha256.Sum256(program))), nil
}

// install puts program in path, whose folder is there. Windows lets a program that runs be
// renamed but not replaced or deleted, so an earlier one makes way, and goes when it can:
// now, or the next time.
func install(program []byte, path string) error {
	name := strings.TrimSuffix(filepath.Base(path), ".exe")
	file, err := os.CreateTemp(filepath.Dir(path), name+"-*.new")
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
	earlier, _ := filepath.Glob(filepath.Join(filepath.Dir(path), name+"-*.old"))
	for _, one := range earlier {
		_ = os.Remove(one)
	}
	return nil
}
