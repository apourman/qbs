package domain

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NoteFolders names the folders a project's work and notes are in. Beside its code each
// starts with a dot, as in a repository.
var NoteFolders = []string{"backlog", "specs", "research", "artifacts"}

// Memory names what Claude remembers about a project. It is read like one of NoteFolders,
// but makes nothing a project.
const Memory = "memory"

// MemorySetting is Claude Code's own setting for the folder of a project's memories. Without it
// Claude names that folder after the path of the code, which every sandbox shares.
const MemorySetting = "autoMemoryDirectory"

// MemorySettings returns settings for Claude Code that have it keep memories in the folder dir,
// for claude --settings or as a whole settings file. dir is a whole path without links in it:
// Claude reads through a link, and refuses to write.
func MemorySettings(dir string) string { return "{" + MemoryLine(dir) + "}" }

// MemoryLine is what MemorySettings says, as one member of a settings file.
func MemoryLine(dir string) string {
	var text bytes.Buffer
	to := json.NewEncoder(&text)
	to.SetEscapeHTML(false)
	_ = to.Encode(dir) // a string always has one
	return `"` + MemorySetting + `": ` + string(bytes.TrimSpace(text.Bytes()))
}

// NoteLists are the files in which agents list a project's notes. They are no notes.
var NoteLists = []string{"artifacts/index.md", Memory + "/MEMORY.md"}

// LooseFolder is the folder in the notes folder that new notes of no project go to.
const LooseFolder = "Loose notes"

// SavingReport is the file in a notes folder in which an automatic save says how it went.
const SavingReport = "Saving status.md"

// LooseNotes are the notes of no project.
type LooseNotes struct {
	// Dir is the notes folder, which may not be there yet.
	Dir string
	// Paths are theirs below Dir, with slashes.
	Paths []string
	// Left names the folders at the top of Dir that hold none, such as those of projects.
	Left []string
}

// BuildOutput names the folders that hold what a build made, so nothing in them is a note.
var BuildOutput = []string{"node_modules", "bin", "obj"}

// MaxFile is the size in bytes up to which qbs reads a file of a project's items or notes.
const MaxFile = 4 << 20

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

// Keepable reports whether the file or folder called name, without what it is in, can have
// versions. Git takes no name that could be its own folder, on any system, and one would
// keep all others out. The rest is what no person wrote.
func Keepable(name string) bool {
	// Some file systems leave out letters that nobody sees.
	seen := strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name))
	return utf8.ValidString(name) && !strings.HasPrefix(seen, ".git") && !strings.HasPrefix(seen, "git~") &&
		!strings.HasPrefix(name, Unfinished) && !slices.Contains(BuildOutput, name)
}

// Unfinished begins the name of a file that qbs still writes, which then takes a note's place.
const Unfinished = ".qbs-"
