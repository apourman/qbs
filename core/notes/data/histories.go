package data

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Histories has the versions of the notes of the projects directly inside Folder.
type Histories struct {
	// Dir holds a repository for each project, <name>-<hash>.git.
	Dir, Folder string
	// FindNotes says where the notes of the project in a folder are.
	FindNotes func(project string) (shared.Notes, error)

	mu   sync.Mutex
	open map[string]*History
}

// at returns the versions of the notes of the project whose code is in the folder project.
// They stay with that folder when its notes move.
func (h *Histories) at(project string) *History {
	real := project
	if at, err := filepath.EvalSymlinks(project); err == nil { // one folder can have several names
		real = at
	}
	hash := sha256.Sum256([]byte(real))
	name := []rune(filepath.Base(real))
	repository := filepath.Join(h.Dir, string(name[:min(len(name), 60)])+"-"+hex.EncodeToString(hash[:6])+".git")
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.open == nil {
		h.open = map[string]*History{}
	}
	if h.open[repository] == nil {
		h.open[repository] = &History{repository: repository, find: func() (map[string]shared.NoteFolder, error) {
			found, err := h.FindNotes(project)
			return found.Folders, err
		}}
	}
	return h.open[repository]
}

// hasNotes reports whether the project in the folder project has any, and not only what
// Claude remembers.
func (h *Histories) hasNotes(project string) (bool, error) {
	found, err := h.FindNotes(project)
	return slices.ContainsFunc(shared.NoteFolders, func(kind string) bool { return found.Folders[kind].There }), err
}

// Of returns the versions of the project called name, a hidden one too, or an error
// matching fs.ErrNotExist. Only a name that the folder lists counts, so none leads out of it.
func (h *Histories) Of(name string) (*History, error) {
	entries, err := os.ReadDir(h.Folder)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() == name }) {
		project := filepath.Join(h.Folder, name)
		history := h.at(project)
		if has, _ := h.hasNotes(project); has || history.exists() {
			return history, nil
		}
	}
	return nil, fmt.Errorf("project %q: %w", name, fs.ErrNotExist)
}

// each calls do with every folder that Home may show.
func (h *Histories) each(do func(name string, history *History, has bool)) error {
	entries, err := os.ReadDir(h.Folder)
	errs := []error{err}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		project := filepath.Join(h.Folder, entry.Name())
		if info, err := os.Stat(project); err != nil || !info.IsDir() {
			continue
		}
		has, err := h.hasNotes(project)
		if err != nil { // where they are is not known, so nothing is known to be gone
			errs = append(errs, err)
			continue
		}
		do(entry.Name(), h.at(project), has)
	}
	return errors.Join(errs...)
}

// All implements notes.Histories.
func (h *Histories) All() ([]notes.History, error) {
	var all []notes.History
	err := h.each(func(_ string, history *History, has bool) {
		if has || history.exists() {
			all = append(all, history)
		}
	})
	return all, err
}

// Lost implements notes.Histories.
func (h *Histories) Lost() ([]string, error) {
	var names []string
	err := h.each(func(name string, history *History, has bool) {
		if !has && history.exists() {
			names = append(names, name)
		}
	})
	return names, err
}

// KeptFiles are Files whose every change qbs can take back: it keeps what a note was
// before and is after it.
type KeptFiles struct {
	Files
	History *History
}

// A change goes on when no version can be made, such as without Git. What must not go on
// then, such as putting an older version in place, asks the History first.

// Write implements notes.Files.
func (f KeptFiles) Write(path string, content []byte, version string) error {
	_, _ = f.History.keepAt(path)
	err := f.Files.Write(path, content, version)
	_, _ = f.History.keepAt(path)
	return err
}

// Move implements notes.Files.
func (f KeptFiles) Move(from, to string) error {
	_, _ = f.History.keepAt(from)
	err := f.Files.Move(from, to)
	_, _ = f.History.keepAt(to, from)
	return err
}

// Delete implements notes.Files.
func (f KeptFiles) Delete(path, version string) error {
	_, _ = f.History.keepAt(path)
	err := f.Files.Delete(path, version)
	_, _ = f.History.keepAt(path)
	return err
}
