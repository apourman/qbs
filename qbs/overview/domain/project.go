// Package domain holds what the Overview page shows across projects: their
// notes and their backlog items.
package domain

import (
	"fmt"
	"io/fs"
	"strings"
)

// Folders names the directories a project keeps its notes and work in. On disk
// each may also start with a dot, as in a repository.
var Folders = []string{"backlog", "specs", "research", "artifacts"}

// Memory names what Claude remembers about a project, which it keeps outside
// the project. It is read like one of Folders, but makes nothing a project.
const Memory = "memory"

// Project is a directory holding at least one of Folders.
type Project struct {
	Name string
	Dir  string
	// Folders maps each of Folders the project has, and Memory, to where it is.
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
