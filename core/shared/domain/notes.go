package domain

// NoteFolders names the folders a project's work and notes are in. Beside its code each
// starts with a dot, as in a repository.
var NoteFolders = []string{"backlog", "specs", "research", "artifacts"}

// Memory names what Claude remembers about a project. It is read like one of NoteFolders,
// but makes nothing a project.
const Memory = "memory"

// NotesCard is the file in a project's folder in the notes folder that says what qbs
// knows about it, such as where its code is.
const NotesCard = "project.md"

// Notes is where a project's notes are, which the notes feature alone decides.
type Notes struct {
	// Dir is the folder they are really in: the project's own in the notes folder, or
	// that of its code. It is "" when it has none.
	Dir string
	// Apart says that they are in the notes folder and qbs keeps nothing beside the code.
	// Otherwise they are beside it, maybe as links, or would be.
	Apart bool
	// Folders maps each of NoteFolders, and Memory, to where it is.
	Folders map[string]NoteFolder
}

// NoteFolder is one kind of a project's notes.
type NoteFolder struct {
	// Path is where it is or, when it is not There, where it belongs.
	Path  string
	There bool
}
