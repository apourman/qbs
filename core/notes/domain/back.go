package domain

import (
	"context"
	"regexp"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

const (
	NoSuchRepository Refusal = "There is no such repository."
	NoSuchBranch     Refusal = "There are no such notes any more. Look again."
)

// savedBranch is a branch as Branch and Sent.Next name them.
var savedBranch = regexp.MustCompile(`^(.+)-[0-9a-f]{12}(?:--[0-9]+)?$`)

// SavedOf returns the beginning of a branch with saved notes, which SavedAs has for the name of its
// project, or Loose. A branch that qbs did not make is none.
func SavedOf(branch string) (start string, ok bool) {
	parts := savedBranch.FindStringSubmatch(branch)
	if parts == nil || noBranch.ReplaceAllString(branch, "-") != branch {
		return "", false
	}
	return parts[1], true
}

// SavedAs reports whether a branch that begins with start can have the notes of the project called
// name. A repository of versions has only the first 60 letters of it.
func SavedAs(name, start string) bool {
	letters := []rune(name)
	return strings.EqualFold(Branch(string(letters[:min(len(letters), 60)])), start)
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
	// Bring gets all that branch has into the repository of versions at dir, where it changes no
	// version, and returns its last commit.
	Bring(ctx context.Context, server, repository, branch, dir string) (commit string, err error)
}

// PutBack is what came of putting saved notes back.
type PutBack struct {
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
	// into the repository at dir. Over has them take the place of notes that differ.
	PutBack(name string, over bool, bring func(dir string) (commit string, err error)) (PutBack, error)
}
