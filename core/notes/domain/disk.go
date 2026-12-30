// Package domain holds what finding and changing a project's notes needs from the outside.
package domain

// Home is a folder with a card in a notes folder.
type Home struct {
	Dir string
	// Code is the folder of code that its card names, or "".
	Code string
	// NotesHere says that its card puts the project's notes in Dir, whatever is beside
	// the code.
	NotesHere bool
}

// Disk looks at the folders of this computer. It changes nothing.
type Disk interface {
	// HasNotes reports whether path is a folder that can hold notes of the project whose
	// code is in the folder project. A link may lead to it, but not to one around project.
	HasNotes(path, project string) bool
	// IsRepository reports whether project is a Git repository's own folder.
	IsRepository(project string) bool
	// Parent returns the folder that path is really in, with its links followed.
	Parent(path string) string
	// Homes returns the folders called name in the notes folders, that of new projects
	// first and then the earlier ones.
	Homes(name string) ([]Home, error)
	// Last returns the folder in a notes folder that had the project's notes when qbs last
	// looked, or none. It may be gone, or have lost its card.
	Last(project string) []Home
	// Same reports whether path is the folder project, by whatever name.
	Same(path, project string) bool
	// Another reports whether path is a folder, and not project.
	Another(path, project string) bool
	// ClaudeMemory returns where Claude keeps what it remembers about project, by its settings.
	ClaudeMemory(project string) string
}
