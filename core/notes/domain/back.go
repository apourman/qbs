package domain

import (
	"context"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

const (
	NoSuchRepository Refusal = "There is no such repository."
	NoSuchBranch     Refusal = "There are no such notes any more. Look again."
)

// savedBranch is a branch as Branch and Sent.Next name them.
var savedBranch = regexp.MustCompile(`^(.+)-[0-9a-f]{12}(?:--[0-9]+)?$`)

// SavedOf returns the beginning of a branch with saved notes, which is the name of its project, or Loose. A branch that qbs did not make is none.
func SavedOf(branch string) (start string, ok bool) {
	parts := savedBranch.FindStringSubmatch(branch)
	if parts == nil || noBranch.ReplaceAllString(parts[1], "-") != parts[1] {
		return "", false
	}
	return parts[1], true
}

// OwnerOf returns the index of the one of projects, by name, whose notes are in a branch that begins with
// start, or -1. The name "" stands for the notes of no project, and starts are the beginnings of all
// branches. A repository on a server can have a plainer name than the project had, such as my-app for my_app.
// That counts only for a project that no branch has the very name of.
//
// ponytail: the notes of a project that is called loose count as those of none, and nothing of them
// comes back. Its branch would have to say which it is.
func OwnerOf(projects, starts []string, start string) int {
	if start == Loose {
		return slices.Index(projects, "")
	}
	// A repository of versions has only the first 60 letters of the name.
	cut := func(name string) string {
		letters := []rune(name)
		return string(letters[:min(len(letters), 60)])
	}
	exact := func(name, start string) bool { return name != "" && strings.EqualFold(Branch(cut(name)), start) }
	if at := slices.IndexFunc(projects, func(name string) bool { return exact(name, start) }); at >= 0 {
		return at
	}
	return slices.IndexFunc(projects, func(name string) bool {
		return name != "" && plain(cut(name)) == plain(start) && !slices.ContainsFunc(starts, func(other string) bool { return exact(name, other) })
	})
}

var noLetters = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func plain(name string) string {
	return strings.Trim(noLetters.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// ProjectOf returns what a project is called whose name is known only by a branch that begins with
// start, or "" for the notes of none.
func ProjectOf(start string) string {
	if start == Loose {
		return ""
	}
	return start
}

// ComesBack reports whether the file at path in a branch is a note, loose or a project's. Somebody
// else can have changed the branch, so nothing but what qbs keeps versions of comes back, and no loose
// note that would make its folder a project's: a card there says what may go online.
func ComesBack(path string, loose bool) bool {
	kinds := append(slices.Clone(shared.NoteFolders), shared.Memory)
	if loose {
		kinds = []string{Loose}
	}
	parts := strings.Split(path, "/")
	if loose && len(parts) > 2 && parts[1] != shared.LooseFolder && slices.ContainsFunc(append([]string{shared.NotesCard, shared.Memory}, shared.NoteFolders...),
		func(name string) bool { return strings.EqualFold(name, parts[2]) }) {
		return false
	}
	return fs.ValidPath(path) && len(parts) > 1 && slices.Contains(kinds, parts[0]) &&
		!slices.ContainsFunc(parts, func(part string) bool { return !shared.Keepable(part) })
}

// SavedThere is a server that notes were saved on, by this computer or another one.
type SavedThere interface {
	// Where is that of a Server.
	Where() (server string, here bool, err error)
	// Find returns the whole name of the user's repository called name, or an error matching
	// fs.ErrNotExist.
	Find(name string) (repository string, err error)
	// Branches returns every branch of repository.
	Branches(ctx context.Context, server, repository string) ([]shared.SavedBranch, error)
	// Bring gets all that branch has into the repository of versions at dir, as shared.Fetched, where
	// it changes no version, and returns its last commit.
	Bring(ctx context.Context, server, repository, branch, dir string) (commit string, err error)
}

// PutBack is what came of putting saved notes back.
type PutBack struct {
	// Refusal says why nothing was, or is "".
	Refusal Refusal
	// Commit is the last one of the branch that they came from.
	Commit string
	// Files counts those that were written.
	Files int
	// Kept are notes that this computer has with something else in them. They stay as they are.
	Kept []string
	// Unfit are names that this computer cannot have.
	Unfit []string
	// Versions says that the earlier versions came too. They do not where this computer has some.
	Versions bool
}

// Restores puts saved notes among those of this computer.
type Restores interface {
	// PutBack puts back those of the project called name, or of no project for "". Bring gets them
	// into the repository at dir. A note that is here with something else in it stays.
	PutBack(name string, bring func(dir string) (commit string, err error)) (PutBack, error)
}
