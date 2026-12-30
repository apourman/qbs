package domain

import (
	"io/fs"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Store reads the projects in a folder and their files, which it never changes. Notes,
// Note and Open take the Project called Loose too, for the notes of no project.
type Store interface {
	// Projects returns every project, by name, the removed ones too.
	Projects() ([]Project, error)
	// Remove remembers that the user took the project called name off the list, and
	// Restore forgets it.
	Remove(name string) error
	Restore(name string) error
	// Profile returns what is known about project. It leaves out what it cannot
	// read.
	Profile(project Project) Profile
	// Notes returns project's notes. When some cannot be read, it returns the
	// rest with an error naming them.
	Notes(project Project) ([]Note, error)
	// Note returns the note at path in project, or an error matching
	// fs.ErrNotExist.
	Note(project Project, path string) (Note, error)
	// Open opens the file at path in project, never one outside its folders.
	Open(project Project, path string) (fs.File, error)
}

// FindNotes says where the notes of the project whose code is in the folder project are,
// which another feature decides.
type FindNotes interface {
	Execute(project string) (shared.Notes, error)
}

// FindLooseNotes says which notes belong to no project, which another feature decides.
type FindLooseNotes interface {
	Execute() (shared.LooseNotes, error)
}

// Work reads the backlog items of a project, which another feature owns.
type Work interface {
	// Items returns project's items. When some cannot be read, it returns the rest
	// with an error naming them.
	Items(project Project) ([]Item, error)
}

// Browser shows the user a web page.
type Browser interface{ Open(url string) }
