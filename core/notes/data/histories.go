package data

import (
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

// Histories has the versions of the notes of the projects directly inside Folder, and of
// those of no project.
type Histories struct {
	// Dir holds a repository for each project, <name>-<hash>.git, which keeps its name.
	Dir, Folder string
	// FindNotes says where the notes of the project in a folder are.
	FindNotes notes.Finder
	// Disk has the notes of no project.
	Disk Disk

	mu   sync.Mutex
	open map[string]*History
}

// at returns the versions of the notes of the project whose code is in the folder project.
// They stay with that folder when its notes move, and when it gets another name or place.
func (h *Histories) at(project string, all map[string]owner) *History {
	return h.in(project, all, false, filepath.Base, func() (shared.Notes, error) { return h.FindNotes.Execute(project) }, nil)
}

// Loose returns the versions of the notes of no project, which stay with the notes folder.
// In them a path begins with notes.Loose.
func (h *Histories) Loose() (*History, error) {
	folders, err := h.Disk.NotesFolders()
	if err != nil {
		return nil, err
	}
	folder := folders[0]
	find := func() (shared.Notes, error) { return shared.Notes{Folders: looseFolder(folder)}, nil }
	return h.in(folder, repositories(h.Dir).owners(), true, func(string) string { return notes.Loose }, find, func(name string, dir bool) bool {
		if dir {
			return searched(folder, name, "")
		}
		return notes.IsLoose(name)
	}), nil
}

// in returns the History of what is in folder. The repository of a new one begins with what
// start makes of the folder.
func (h *Histories) in(folder string, all map[string]owner, loose bool, start func(string) string, find func() (shared.Notes, error), takes func(string, bool) bool) *History {
	real := folder
	if at, err := filepath.EvalSymlinks(folder); err == nil { // one folder can have several names
		real = at
	}
	dir := repositories(h.Dir)
	get := func(name string) *History {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.open == nil {
			h.open = map[string]*History{}
		}
		key := name + "\x00" + folder
		if h.open[key] == nil {
			h.open[key] = &History{repository: filepath.Join(h.Dir, name), owner: owner{Folder: real, Loose: loose}, folder: folder, find: find, takes: takes}
		}
		return h.open[key]
	}
	if name, of, ok := marked(real, loose, func(name string) (owner, bool) { of, ok := all[name]; return of, ok }); ok {
		if of.Folder != real {
			of.Folder = real
			_ = dir.setOwner(name, of) // or the next look does
		}
		return get(name)
	}
	free := dir.free(start(real), real)
	for name, of := range all {
		if of.Folder != real || of.Loose != loose {
			continue
		}
		// Without its mark it may be another project, in the place of one that was renamed
		// or deleted, or the same one, cloned again.
		if !loose && h.elsewhere(name, real) {
			continue
		}
		history := get(name)
		switch has, same, err := history.shares(); {
		case err != nil || !has:
			return history
		case same:
			_ = setMark(real, name)
			return history
		case setMark(real, free) != nil: // so it cannot be told, and the place decides
			return history
		}
	}
	return get(free)
}

// elsewhere reports whether another project than the one in folder has the mark for name.
func (h *Histories) elsewhere(name, folder string) bool {
	entries, _ := os.ReadDir(h.Folder)
	return slices.ContainsFunc(entries, func(entry fs.DirEntry) bool {
		at, err := filepath.EvalSymlinks(filepath.Join(h.Folder, entry.Name()))
		return err == nil && at != folder && slices.Contains(marks(at), name)
	})
}

// hasNotes reports whether the project in the folder project has any, and not only what
// Claude remembers.
func (h *Histories) hasNotes(project string) (bool, error) {
	found, err := h.FindNotes.Execute(project)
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
		history := h.at(project, repositories(h.Dir).owners())
		if has, _ := h.hasNotes(project); has || history.any() {
			return history, nil
		}
	}
	return nil, fmt.Errorf("project %q: %w", name, fs.ErrNotExist)
}

// each calls do with every folder that Home may show.
func (h *Histories) each(do func(name string, history *History, has bool)) error {
	entries, err := os.ReadDir(h.Folder)
	errs, all := []error{err}, repositories(h.Dir).owners()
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
		do(entry.Name(), h.at(project, all), has)
	}
	return errors.Join(errs...)
}

// All implements notes.Histories.
func (h *Histories) All() ([]notes.History, error) {
	var all []notes.History
	err := h.each(func(_ string, history *History, has bool) {
		if has || history.any() {
			all = append(all, history)
		}
	})
	loose, failed := h.Loose()
	if failed == nil {
		all = append(all, loose)
	}
	return all, errors.Join(err, failed)
}

// Kept implements notes.Histories.
func (h *Histories) Kept() ([]string, error) {
	var names []string
	err := h.each(func(name string, history *History, _ bool) {
		if history.any() {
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
	if err := f.History.putHome(); err != nil {
		return err
	}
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
