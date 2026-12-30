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
		if notes.Moved(name, there) {
			folder = shared.NoteFolder{Path: path, There: there}
		}
		found.Folders[name] = folder
	}
	return found, nil
}

// beside returns the folder called name beside project's code.
func (u FindNotesUseCase) beside(project, name string) shared.NoteFolder {
	names := notes.Beside(name, u.disk.IsRepository(project))
	for _, called := range names {
		if path := filepath.Join(project, called); u.disk.HasNotes(path, project) {
			return shared.NoteFolder{Path: path, There: true}
		}
	}
	return shared.NoteFolder{Path: filepath.Join(project, names[0])}
}

// home returns project's folder in the notes folders, or "". It has the name of the code's
// folder.
func (u FindNotesUseCase) home(project string) (string, error) {
	homes, err := u.disk.Homes(filepath.Base(project))
	if own := notes.Own(homes, func(code string) bool { return u.disk.Another(code, project) }); own != "" {
		return own, nil
	}
	return "", err
}
