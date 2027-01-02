package data

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	notes "github.com/apourman/qbs/core/notes/domain"
	limit "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Files are the notes in Folders, as shared.Notes has them.
type Files struct {
	Folders map[string]shared.NoteFolder
	// Writing lets one change happen at a time, so that of two windows that save one
	// note, the second finds what the first wrote.
	Writing sync.Locker
	// Refuses reports whether what comes after the note folder in a path is none of
	// these notes, or is nil.
	Refuses func(rest string) bool
}

// open returns the note folder that path is in, as a root that nothing leads out of, and
// the rest of path as this system writes it. The caller closes the root.
func (f Files) open(path string) (*os.Root, string, error) {
	folder, rest, _ := strings.Cut(path, "/")
	missing := fmt.Errorf("%s: %w", path, fs.ErrNotExist)
	// It refuses what means something else on Windows, such as a backslash or a drive.
	name, err := filepath.Localize(rest)
	if err != nil || rest == "" || !f.Folders[folder].There || f.refuses(rest) {
		return nil, "", missing
	}
	root, err := os.OpenRoot(f.Folders[folder].Path)
	return root, name, err
}

func (f Files) refuses(rest string) bool { return f.Refuses != nil && f.Refuses(rest) }

// Read implements notes.Files.
func (f Files) Read(path string) ([]byte, error) {
	root, name, err := f.open(path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return read(root, name)
}

func read(root *os.Root, name string) ([]byte, error) {
	if err := own(root, name); err != nil {
		return nil, err
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return (&limit.Allowance{}).Read(filepath.ToSlash(name), file)
}

// own fails unless there is an ordinary file at name. To write over a link would put a file
// in its place, and to open a named pipe would wait for a writer.
func own(root *os.Root, name string) error {
	info, err := root.Lstat(name)
	if err == nil && !info.Mode().IsRegular() {
		return notes.ErrLinked
	}
	return err
}

// expect fails unless the note at name has the version.
func expect(root *os.Root, name, version string) error {
	content, err := read(root, name)
	if err == nil && notes.Version(content) != version {
		return notes.ErrChanged
	}
	return err
}

// Write implements notes.Files. The content goes to a file beside the note, which then
// takes its place, so that a note is never half written.
func (f Files) Write(path string, content []byte, version string) error {
	f.Writing.Lock()
	defer f.Writing.Unlock()
	folder, rest, _ := strings.Cut(path, "/")
	if f.refuses(rest) {
		return fmt.Errorf("%s: %w: %w", path, notes.ErrInProject, fs.ErrNotExist)
	}
	if at, known := f.Folders[folder]; version == "" && known && !at.There {
		// Mkdir fails where anything is, such as a link that FindNotes did not follow.
		if err := os.Mkdir(at.Path, 0o755); err != nil {
			return err
		}
		f.Folders[folder] = shared.NoteFolder{Path: at.Path, There: true}
	}
	root, name, err := f.open(path)
	if err != nil {
		return err
	}
	defer root.Close()
	mode := fs.FileMode(0o644)
	if version == "" {
		if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
	} else {
		// A file that may not be written stays, though the folder would let it be replaced.
		file, err := root.OpenFile(name, os.O_WRONLY, 0)
		if errors.Is(err, fs.ErrNotExist) {
			return notes.ErrChanged
		}
		if err != nil {
			return err
		}
		info, err := file.Stat()
		file.Close()
		if err != nil {
			return err
		}
		mode = info.Mode().Perm()
	}
	beside := filepath.Join(filepath.Dir(name), shared.Unfinished+rand.Text())
	defer root.Remove(beside) // which is gone by then, unless something failed
	if err := put(root, beside, content, mode); err != nil {
		return err
	}
	if version == "" {
		err := claim(root, name, func() error { return root.Rename(beside, name) })
		if errors.Is(err, fs.ErrExist) {
			return notes.ErrChanged
		}
		return err
	}
	// ponytail: another program can still write between this look and the rename, a moment
	// that no system lets us close. The versions that qbs keeps are what helps then.
	if err := expect(root, name, version); errors.Is(err, fs.ErrNotExist) {
		return notes.ErrChanged
	} else if err != nil {
		return err
	}
	return root.Rename(beside, name)
}

// put writes content to a new file and waits until it is on the disk.
func put(root *os.Root, name string, content []byte, mode fs.FileMode) error {
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	// Some file systems, such as a Windows disk in WSL, keep no mode.
	_ = file.Chmod(mode)
	return errors.Join(err, file.Sync(), file.Close())
}

// claim makes an empty file at name, which fails when anything is there, and has fill put
// another in its place. A rename alone would go over what is there.
func claim(root *os.Root, name string, fill func() error) error {
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	file.Close()
	if err := fill(); err != nil {
		_ = root.Remove(name)
		return err
	}
	return nil
}

// Move implements notes.Files.
func (f Files) Move(from, to string) error {
	f.Writing.Lock()
	defer f.Writing.Unlock()
	root, was, err := f.open(from)
	if err != nil {
		return err
	}
	defer root.Close()
	folder, _, _ := strings.Cut(from, "/")
	rest, same := strings.CutPrefix(to, folder+"/")
	name, err := filepath.Localize(rest)
	if err != nil || !same || rest == "" {
		return fmt.Errorf("%s is not in %s", to, folder)
	}
	if f.refuses(rest) {
		return fmt.Errorf("%s: %w", to, notes.ErrInProject)
	}
	if err := own(root, was); err != nil {
		return err
	}
	rename := func() error { return root.Rename(was, name) }
	// Where case makes no difference, a note is itself in the way of its new case.
	old, _ := root.Lstat(was)
	if there, err := root.Lstat(name); err == nil && strings.EqualFold(was, name) && os.SameFile(old, there) {
		return rename()
	}
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return claim(root, name, rename)
}

// Delete implements notes.Files.
func (f Files) Delete(path, version string) error {
	f.Writing.Lock()
	defer f.Writing.Unlock()
	root, name, err := f.open(path)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := expect(root, name, version); err != nil {
		return err
	}
	return root.Remove(name)
}
