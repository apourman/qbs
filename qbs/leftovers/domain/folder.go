// Package domain holds the rules for what old agent sessions left in a
// repository: which worktrees and build output may go, and why the rest stays.
package domain

import (
	"regexp"
	"slices"
	"time"
)

// idleAfter is how long nothing in a folder may have changed before it can go.
const idleAfter = 3 * 24 * time.Hour

// appMade matches the names the Claude app gives the worktrees it makes. The
// app removes those itself, and their session may belong to another account.
var appMade = regexp.MustCompile(`-[0-9a-fA-F]{6}$`)

var buildNames = []string{"target", "bin", "obj", "node_modules", "build", "dist", ".gradle"}

// Folder is one folder a session may have left: a linked worktree, or a folder
// in .claude/worktrees that Git no longer lists.
type Folder struct {
	Path string
	Name string
	// Size is the disk space of everything in it besides Build.
	Size  int64
	Build []Build
	// Changed is when something in it last changed.
	Changed time.Time
	// InUse means a running process has its working directory inside.
	InUse bool
	// Outside means it is not in the repository's own folder, as with the
	// worktrees Codex makes.
	Outside bool
	// Unlisted means Git no longer lists it as a worktree.
	Unlisted bool
	Locked   bool
	// OnBranch means a local branch holds its commit.
	OnBranch bool
	// Uncommitted is an uncommitted or untracked file outside Build, if any.
	Uncommitted string
	// Unique is an ignored file outside Build that is neither a link nor the
	// same as the primary checkout's copy, if any. In an unlisted folder it is
	// any file at all.
	Unique string
	// Nested is another Git repository inside it, if any.
	Nested string
	// Unread says why it could not be checked, if it could not.
	Unread string
}

// Build is a build output directory.
type Build struct {
	Path string
	Size int64
}

// Directory is what decides whether a directory is build output.
type Directory struct {
	Name string
	// Tracked means Git tracks a file in it.
	Tracked bool
	// Tagged means it carries a CACHEDIR.TAG.
	Tagged bool
	// Ignored asks Git whether it ignores the directory.
	Ignored func() (bool, error)
}

// IsBuildOutput reports whether a build can make the directory again.
func (d Directory) IsBuildOutput() (bool, error) {
	if d.Tracked {
		return false, nil
	}
	if d.Tagged {
		return true, nil
	}
	if !slices.Contains(buildNames, d.Name) {
		return false, nil
	}
	return d.Ignored()
}

// KeepAll returns why nothing in the folder may go, its build output
// included, or "" when the build output may.
func (f Folder) KeepAll(now time.Time) string {
	switch {
	case f.Unread != "":
		return "could not be checked: " + f.Unread
	case f.Outside:
		return "outside the repository's folder"
	case f.InUse:
		return "a running process works in it"
	case now.Sub(f.Changed) < idleAfter:
		return "changed within 3 days"
	}
	return ""
}

// Keep returns why the folder itself must stay, or "" when it may go.
func (f Folder) Keep(now time.Time) string {
	if reason := f.KeepAll(now); reason != "" {
		return reason
	}
	switch {
	case f.Nested != "":
		return "holds another Git repository: " + f.Nested
	case f.Unlisted && f.Unique != "":
		return "Git no longer lists it, and it holds other files: " + f.Unique
	case f.Unlisted:
		return ""
	case f.Locked:
		return "locked"
	case appMade.MatchString(f.Name):
		return "made by the Claude app: archive its session"
	case f.Uncommitted != "":
		return "uncommitted or untracked file: " + f.Uncommitted
	case !f.OnBranch:
		return "its commit is on no branch"
	case f.Unique != "":
		return "ignored file unlike the primary checkout's: " + f.Unique
	}
	return ""
}
