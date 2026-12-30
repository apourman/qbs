// Package usecases finds and changes a project's notes.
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
// primary checkout of a repository with several. A card that puts them in the notes folder
// counts first, so a stray folder beside the code hides nothing. Then those beside the code
// count, so a project that was not moved is where it always was. Without any of these, they
// are where they were last, such as when their whole folder was deleted, or the project was
// renamed and its card has the old name.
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
	// They have the name of the code's folder.
	homes, err := u.disk.Homes(filepath.Base(project))
	home := notes.Settled(homes, func(code string) bool { return u.disk.Same(code, project) })
	if home == "" {
		if found.Dir != "" {
			return found, nil
		}
		another := func(code string) bool { return u.disk.Another(code, project) }
		if home = notes.Own(homes, another); home == "" {
			home = notes.Own(u.disk.Last(project), another)
		}
	}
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
