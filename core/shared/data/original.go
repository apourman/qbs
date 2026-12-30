package data

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Entry is a file, a folder or a link below a folder.
type Entry struct {
	// Path is its path there, with slashes.
	Path    string
	Dir     bool
	Size    int64
	Changed time.Time
	Mode    fs.FileMode
	// Link is where a link leads, as it is written there, or "".
	Link string
	// Closed says that it is a folder that this user may not look into.
	Closed bool
}

// Real is what a path leads to once its links are followed. Path is "" when there is nothing.
type Real struct {
	Path string
	Dir  bool
}

// Original is the system that a project to bring in is on. Nothing here changes a file of it,
// but for Put, which makes a folder of its own.
type Original interface {
	// Home is the user's home folder there.
	Home() (string, error)
	// Join, Dir and Base take paths apart as that system writes them.
	Join(parts ...string) string
	Dir(path string) string
	Base(path string) string
	// Real follows paths.
	Real(paths ...string) ([]Real, error)
	// Read returns the first limit bytes of a file, or an error matching fs.ErrNotExist.
	Read(path string, limit int64) ([]byte, error)
	// List returns what is in dir at the paths in, or everywhere without any, and below. It
	// follows no link, and leaves out the paths in skip.
	List(dir string, in, skip []string) ([]Entry, error)
	// Send hands the files at paths below dir to take, one after another and in any order.
	Send(dir string, paths []string, take func(path string, content io.Reader) error) error
	// Git runs Git there. What it prints goes to out.
	Git(out io.Writer, in io.Reader, args ...string) error
	// Put writes files into a new folder for what is only needed for a moment, away from
	// everything else, until drop is called.
	Put(files map[string][]byte) (dir string, drop func(), err error)
}

// OpenOriginal returns the system that place is on.
func OpenOriginal(place shared.Place) Original {
	if place.WSL {
		return linux{place.Distro}
	}
	volumes := []string{filepath.VolumeName(place.Folder)}
	if real, err := RealPath(place.Folder); err == nil { // a drive can stand for a shared folder
		volumes = append(volumes, filepath.VolumeName(real))
	}
	return here{volumes}
}

// quiet is what keeps Git there from writing in a repository that it only looks at, and from
// asking.
var quiet = []string{"GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}

// here is this computer. A project can name folders of another one, where Windows would sign the
// user in, so qbs goes to none but the one that the user named, on volumes.
type here struct{ volumes []string }

// far reports whether path is on another computer than the project.
func (h here) far(path string) bool {
	volume := filepath.VolumeName(path)
	return len(volume) > 2 && !slices.ContainsFunc(h.volumes, func(known string) bool { return strings.EqualFold(volume, known) })
}

func (here) Home() (string, error)       { return os.UserHomeDir() }
func (here) Join(parts ...string) string { return filepath.Join(parts...) }
func (here) Dir(path string) string      { return filepath.Dir(path) }
func (here) Base(path string) string     { return filepath.Base(path) }

func (h here) Real(paths ...string) ([]Real, error) {
	found := make([]Real, len(paths))
	for i, path := range paths {
		if h.far(path) {
			continue
		}
		if info, err := os.Stat(path); err == nil {
			// One that this user may not open is itself.
			found[i] = Real{path, info.IsDir()}
			if real, err := RealPath(path); err == nil {
				found[i].Path = real
			}
		}
	}
	return found, nil
}

func (h here) Read(path string, limit int64) ([]byte, error) {
	if h.far(path) {
		return nil, fmt.Errorf("%s: %w", path, fs.ErrNotExist)
	}
	// Reading anything but a file, such as a pipe, could take forever.
	if info, err := os.Stat(path); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is no ordinary file", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit))
}

func (here) List(dir string, in, skip []string) ([]Entry, error) {
	if len(in) == 0 {
		in = []string{"."}
	}
	var list []Entry
	for _, start := range in {
		err := filepath.WalkDir(filepath.Join(dir, filepath.FromSlash(start)), func(path string, entry fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrPermission) && entry != nil && entry.IsDir() {
				// It was listed before it was opened.
				list[len(list)-1].Closed = true
				return fs.SkipDir
			}
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil || rel == "." {
				return err
			}
			rel = filepath.ToSlash(rel)
			if slices.Contains(skip, rel) {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil // gone meanwhile
			}
			if err != nil {
				return err
			}
			one := Entry{Path: rel, Dir: entry.IsDir(), Size: info.Size(), Changed: info.ModTime(), Mode: info.Mode().Perm()}
			switch kind := info.Mode().Type(); {
			case kind&(fs.ModeSymlink|fs.ModeIrregular) != 0: // Go calls a Windows junction irregular
				if one.Link, err = os.Readlink(path); err != nil {
					one.Link = "something that cannot be read" // Windows has other kinds too
				}
			case kind != 0 && !one.Dir:
				return nil // a pipe or a socket, which holds nothing to copy
			}
			list = append(list, one)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (here) Send(dir string, paths []string, take func(string, io.Reader) error) error {
	for _, path := range paths {
		file, err := os.Open(filepath.Join(dir, filepath.FromSlash(path)))
		if errors.Is(err, fs.ErrNotExist) {
			continue // the next look finds that it is gone
		}
		if err != nil {
			return err
		}
		err = take(path, file)
		file.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (here) Git(out io.Writer, in io.Reader, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Env = append(GitEnviron(), quiet...)
	// It runs in no project, so none is asked for its settings.
	cmd.Dir = os.TempDir()
	return speak(cmd, out, in, "git")
}

func (here) Put(files map[string][]byte) (string, func(), error) {
	dir, err := os.MkdirTemp("", "qbs-look-")
	if err != nil {
		return "", nil, err
	}
	drop := func() { _ = os.RemoveAll(dir) }
	for name, content := range files {
		at := filepath.Join(dir, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(at), 0o700); err == nil {
			err = os.WriteFile(at, content, 0o600)
		}
		if err != nil {
			drop()
			return "", nil, err
		}
	}
	return dir, drop, nil
}

// Said is a program that ended with an error, and its own words.
type Said struct {
	Words string
	Err   error
}

func (s Said) Error() string { return s.Words }
func (s Said) Unwrap() error { return s.Err }

// speak runs cmd without a window, and fails with its words.
func speak(cmd *exec.Cmd, out io.Writer, in io.Reader, name string) error {
	var problem bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &problem
	cmd.WaitDelay = 5 * time.Second
	hide(cmd)
	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("the program %s is not installed on this computer: %w", name, err)
	}
	if err == nil {
		return nil
	}
	words := strings.TrimSpace(problem.String())
	if words == "" {
		words = fmt.Sprintf("%s: %v", name, err)
	}
	return Said{words, err}
}
