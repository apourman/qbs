package data

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	shared "github.com/apourman/qbs/core/shared/data"
)

// UserInstallation keeps qbs on Linux in the user's own folders, where installing and
// updating need no administrator.
type UserInstallation struct {
	// Desktop has the icon's picture and the licences.
	Desktop Desktop
	// Settings is the folder of this user's own settings of qbs.
	Settings string
	// NotesFolder says where the user's notes are.
	NotesFolder func() string
}

// Notes implements domain.UserInstallation.
func (i UserInstallation) Notes() string { return i.NotesFolder() }

// places are the files that an installation is made of.
type places struct{ program, licences, entry, picture string }

func (UserInstallation) places() (places, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return places{}, err
	}
	data, err := dataHome()
	entry, picture := linuxIcon(data)
	return places{filepath.Join(home, ".local", "bin", "qbs"), filepath.Join(data, "doc", "qbs"), entry, picture}, err
}

// Find takes qbs to be installed where its licences are, which only an installation puts
// there. A qbs that was built or copied by hand has none.
func (i UserInstallation) Find() (string, bool, error) {
	at, err := i.places()
	if err != nil {
		return "", false, err
	}
	_, err = os.Stat(filepath.Join(at.licences, "LICENSE"))
	if errors.Is(err, fs.ErrNotExist) {
		return at.program, false, nil
	}
	return at.program, err == nil, err
}

// Projects reads the folder off the icon, which is the last of its command's words.
func (i UserInstallation) Projects() (string, error) {
	at, err := i.places()
	if err != nil {
		return "", err
	}
	entry, err := os.ReadFile(at.entry)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	for line := range strings.Lines(string(entry)) {
		if words := strings.Split(line, `"`); strings.HasPrefix(line, "Exec=") && len(words) > 4 {
			return words[len(words)-2], nil
		}
	}
	return "", err
}

// Put implements domain.UserInstallation.
func (i UserInstallation) Put() (bool, error) {
	at, err := i.places()
	if err != nil {
		return false, err
	}
	self, err := os.Executable()
	if err != nil {
		return false, err
	}
	folder := filepath.Dir(at.program)
	if !sameFile(self, at.program) {
		whole, err := os.ReadFile(self)
		if err != nil {
			return false, err
		}
		if err := errors.Join(os.MkdirAll(folder, 0o755), shared.PutProgram(whole, at.program, 0o755, nil)); err != nil {
			return false, err
		}
	}
	return slices.Contains(filepath.SplitList(os.Getenv("PATH")), folder),
		errors.Join(write(filepath.Join(at.licences, "LICENSE"), i.Desktop.Licence), write(filepath.Join(at.licences, "THIRD_PARTY_NOTICES.md"), i.Desktop.Notices))
}

// AddIcon implements domain.UserInstallation.
func (i UserInstallation) AddIcon(projects string) error {
	at, err := i.places()
	if err != nil {
		return err
	}
	command, err := quoted([]string{at.program, "app", "--from-icon", projects})
	if err != nil {
		return err
	}
	return i.Desktop.addToLinux(command)
}

// Open starts qbs in a session of its own, so it goes on when the terminal closes.
func (i UserInstallation) Open(projects string) (bool, error) {
	// The first start of a new user has no folder of projects yet.
	if err := os.MkdirAll(projects, 0o755); err != nil {
		return false, err
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return false, nil
	}
	at, err := i.places()
	if err != nil {
		return false, err
	}
	cmd := exec.Command(at.program, "app", "--from-icon", projects)
	cmd.Dir = projects
	ownSession(cmd)
	if err := cmd.Start(); err != nil {
		return false, err
	}
	return true, cmd.Process.Release()
}

// Remove implements domain.UserInstallation.
func (i UserInstallation) Remove() error {
	at, err := i.places()
	if err != nil {
		return err
	}
	stop(at.program)
	entry, err := os.ReadFile(at.entry)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	files := []string{at.program, filepath.Join(at.licences, "LICENSE"), filepath.Join(at.licences, "THIRD_PARTY_NOTICES.md")}
	// An icon that starts another qbs stays.
	if strings.Contains(string(entry), `"`+at.program+`"`) {
		files = append(files, at.entry, at.picture)
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	_ = os.Remove(at.licences) // it stays when something else is in it
	return os.RemoveAll(i.Settings)
}

// stop asks every other process that runs program to end, also one from before an update.
func stop(program string) {
	if resolved, err := filepath.EvalSymlinks(program); err == nil {
		program = resolved
	}
	links, _ := filepath.Glob("/proc/[0-9]*/exe")
	for _, link := range links {
		runs, err := os.Readlink(link)
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(link)))
		if err != nil || pid == os.Getpid() || strings.TrimSuffix(runs, " (deleted)") != program {
			continue
		}
		if process, err := os.FindProcess(pid); err == nil {
			_ = process.Signal(syscall.SIGTERM)
		}
	}
}
