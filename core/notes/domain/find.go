package domain

import (
	"path/filepath"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Find finds the notes of the project whose code is in the folder project, which is the
// primary checkout of a repository with several. A card that puts them in the notes folder
// counts first, so a stray folder beside the code hides nothing. Then those beside the code
// count, so a project that was not moved is where it always was. Without any of these, they
// are where they were last, such as when their whole folder was deleted, or the project was
// renamed and its card has the old name.
//
// When the notes folders cannot be read, it returns an error with where the notes would
// be beside the code, but only for a project that has none there.
func Find(disk Disk, project string) (shared.Notes, error) {
	claude := disk.ClaudeMemory(project)
	found := shared.Notes{Folders: map[string]shared.NoteFolder{shared.Memory: {Path: claude, There: disk.HasNotes(claude, project)}}}
	for _, name := range shared.NoteFolders {
		folder := BesideCode(disk, project, name)
		found.Folders[name] = folder
		if folder.There && found.Dir == "" {
			found.Dir = disk.Parent(folder.Path)
		}
	}
	home, err := InNotesFolder(disk, project, found.Dir != "")
	if home == "" {
		if found.Dir != "" {
			return found, nil
		}
		return found, err
	}
	found.Dir, found.Apart = home, true
	for name, folder := range found.Folders {
		path := filepath.Join(home, name)
		there := disk.HasNotes(path, project)
		if Moved(name, there) {
			folder = shared.NoteFolder{Path: path, There: there}
		}
		found.Folders[name] = folder
	}
	return found, nil
}

// InNotesFolder returns the project's folder in the notes folder, or "" when its notes are not there.
// withCode says that there are notes beside the code. Then only a card that says where they
// are counts.
func InNotesFolder(disk Disk, project string, withCode bool) (home string, err error) {
	// It has the name of the code's folder.
	homes, err := disk.Homes(filepath.Base(project))
	home = Settled(homes, func(code string) bool { return disk.Same(code, project) })
	if home == "" && !withCode {
		another := func(code string) bool { return disk.Another(code, project) }
		if home = Own(homes, another); home == "" {
			home = Own(disk.Last(project), another)
		}
	}
	return home, err
}

// BesideCode returns the folder called name beside project's code.
func BesideCode(disk Disk, project, name string) shared.NoteFolder {
	names := Beside(name, disk.IsRepository(project))
	for _, called := range names {
		if path := filepath.Join(project, called); disk.HasNotes(path, project) {
			return shared.NoteFolder{Path: path, There: true}
		}
	}
	return shared.NoteFolder{Path: filepath.Join(project, names[0])}
}
