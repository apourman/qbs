package domain

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Loose notes belong to no project. They are the files of the notes folder that are in no
// project's folder. Loose is what their path begins with where a use case takes one, as a
// project's begins with a note folder: loose/Loose notes/idea.md is the file
// Loose notes/idea.md of the notes folder.
const Loose = "loose"

// Shelf has the notes of no project.
type Shelf interface {
	// Loose returns them. When the notes folder is not there, there are none. When some
	// folders cannot be read, it returns the rest with an error naming them.
	Loose() (shared.LooseNotes, error)
}

// IsLoose reports whether the file at rel, below the notes folder and in no project's
// folder, is a note: Markdown or HTML that is not hidden, made by a build, or the report
// of an automatic save.
func IsLoose(rel string) bool {
	if !fs.ValidPath(rel) || rel == shared.SavingReport {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") || slices.Contains(shared.BuildOutput, part) {
			return false
		}
	}
	return strings.HasSuffix(rel, ".md") || strings.HasSuffix(rel, ".html")
}

// Searched reports whether there may be loose notes in the folder at dir below the notes
// folder, where has reports whether something is in that folder. A folder at the top is a
// project's when it holds a card or a project's notes.
func Searched(dir string, has func(name string) bool) bool {
	name := path.Base(dir)
	if strings.HasPrefix(name, ".") || slices.Contains(shared.BuildOutput, name) {
		return false
	}
	if dir != name || name == shared.LooseFolder {
		return true
	}
	holds := func(kind string) bool { return has(kind) || has("."+kind) }
	return !has(shared.NotesCard) && !holds(shared.Memory) && !slices.ContainsFunc(shared.NoteFolders, holds)
}

// Filed returns where the loose note at path goes in a project, in its specs or research.
// It keeps the name of its file.
func Filed(loose, folder string) (string, Refusal) {
	name := strings.TrimSuffix(path.Base(loose), ".md")
	var to string
	switch folder {
	case "specs":
		to = "specs/" + name + "/spec.md"
	case "research":
		to = "research/" + name + ".md"
	default:
		return "", NoKind
	}
	if !Nameable(to) {
		return "", BadName
	}
	return to, ""
}
