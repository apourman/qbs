// Package domain holds what the Overview page shows across projects: their
// notes and their backlog items.
package domain

import (
	"fmt"
	"io/fs"
	"strings"
)

// Project is a directory of code with at least one of shared.NoteFolders, which may be
// elsewhere.
type Project struct {
	Name string
	Dir  string
	// NotesDir is the directory its note folders are really in, which is not the
	// project's own when they are links or in the notes folder.
	NotesDir string
	// Apart says that its notes have a home in the notes folder, which it has only on purpose.
	Apart bool
	// Folders maps each of shared.NoteFolders the project has, and shared.Memory, to
	// where it is.
	Folders map[string]string
	// Removed says that the user took it off the list. Its files are as they were.
	Removed bool
}

// Hidden reports whether Home leaves out the project called name. Its board still opens.
func Hidden(name string) bool { return strings.HasPrefix(name, ".") }

// Find returns the project called name, or an error matching fs.ErrNotExist.
func Find(projects []Project, name string) (Project, error) {
	for _, project := range projects {
		if project.Name == name {
			return project, nil
		}
	}
	return Project{}, fmt.Errorf("project %q: %w", name, fs.ErrNotExist)
}
