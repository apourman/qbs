package domain

// Kept is where Claude keeps what it remembers about a project.
type Kept struct {
	Dir string
	// ForAll says that it is one folder for all of the user's projects, by a setting of theirs.
	ForAll bool
	// Unseen says that Claude's settings name a folder that qbs does not look at, so Dir is not
	// the one.
	Unseen bool
	// Others are other folders of code that Claude has Dir for too, since it names it after the
	// path of the code. What is in it can be theirs.
	Others []string
	// Named says that the project's own settings name Dir.
	Named bool
}

// Setting is a line that a file on this computer needs, so that Claude keeps the memories of a
// project where they belong.
type Setting struct {
	File string
	// New says that there is no such file yet.
	New  bool
	Line string
	// Was is the folder that the file names now, or "".
	Was string
	// ForGit says that it is a file of Git's, for it to leave Claude's settings out of the
	// project.
	ForGit bool
}

// ClaudeSettings are the user's settings for Claude Code. qbs changes only those of a project
// that are for this computer alone, and remembers what was there.
type ClaudeSettings interface {
	// Keeps returns where Claude keeps the memories of project now, and Own where it would
	// without what qbs changed.
	Keeps(project string) Kept
	Own(project string) Kept
	// Real returns the path of the folder dir without links in it, since Claude writes no
	// memory through one. The end of it need not be there yet.
	Real(dir string) string
	// Missing returns what the settings need for Claude to keep them in dir, wherever it works
	// on project. It fails with Refused when qbs cannot change a file.
	Missing(project, dir string) ([]Setting, error)
	// Point changes that, and remembers first what was there.
	Point(project, dir string) error
	// Restore puts back what was there. It returns the files that name another folder by now, which
	// it leaves as they are.
	Restore(project string) (left []string, err error)
}

// MemoryState is where Claude keeps the memories of a project.
type MemoryState string

const (
	// NoPlace says that the project has no folder in the notes folder that they could be in.
	NoPlace MemoryState = "none"
	// InOwnFolder says that Claude keeps them in a folder of its own.
	InOwnFolder MemoryState = "own"
	// WithNotes says that it keeps them with the project's notes.
	WithNotes MemoryState = "notes"
)
