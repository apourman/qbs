// Package usecases holds the one use case that knows where a project's notes are.
package usecases

import (
	"path/filepath"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// FindNotesUseCase says where a project's notes are.
type FindNotesUseCase struct{ disk notes.Disk }

// NewFindNotesUseCase returns the use case over disk.
func NewFindNotesUseCase(disk notes.Disk) FindNotesUseCase { return FindNotesUseCase{disk} }

// Execute finds the notes of the project whose code is in the folder project, which is the
// primary checkout of a repository with several. Those beside its code count first, so a
// project that was not moved is where it always was.
//
// When the notes folders cannot be read, it returns an error with where the notes would
// be beside the code, but only for a project that has none there.
func (u FindNotesUseCase) Execute(project string) (shared.Notes, error) {
	claude := u.disk.ClaudeMemory(project)
	found := shared.Notes{Folders: map[string]shared.NoteFolder{shared.Memory: {Path: claude, There: u.disk.HasNotes(claude, project)}}}
	for _, name := range shared.NoteFolders {
		folder := u.beside(project, name)
		found.Folders[name] = folder
		if folder.There && found.Dir == "" {
			found.Dir = u.disk.Parent(folder.Path)
		}
	}
	if found.Dir != "" {
		return found, nil
	}
	home, err := u.home(project)
	if home == "" {
		return found, err
	}
	found.Dir, found.Apart = home, true
	for name, folder := range found.Folders {
		path := filepath.Join(home, name)
		there := u.disk.HasNotes(path, project)
		// Until a project's memories are moved, Claude keeps them in a folder of its own.
		if there || name != shared.Memory {
			folder = shared.NoteFolder{Path: path, There: there}
		}
		found.Folders[name] = folder
	}
	return found, nil
}

// beside returns the folder called name beside project's code. In a repository only one
// that starts with a dot counts, since it may keep code in a directory called specs.
func (u FindNotesUseCase) beside(project, name string) shared.NoteFolder {
	dotted, plain := filepath.Join(project, "."+name), filepath.Join(project, name)
	switch {
	case u.disk.HasNotes(dotted, project):
		return shared.NoteFolder{Path: dotted, There: true}
	case !u.disk.IsRepository(project) && u.disk.HasNotes(plain, project):
		return shared.NoteFolder{Path: plain, There: true}
	}
	return shared.NoteFolder{Path: dotted}
}

// home returns project's folder in the notes folders, or "". It has the name of the code's
// folder, and a card that names no other folder there is: two projects may have one name.
func (u FindNotesUseCase) home(project string) (string, error) {
	homes, err := u.disk.Homes(filepath.Base(project))
	for _, home := range homes {
		if !u.disk.Another(home.Code, project) {
			return home.Dir, nil
		}
	}
	return "", err
}
