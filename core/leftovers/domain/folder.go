// Package domain holds the rules for what old agent sessions left in a
// repository: which worktrees and build output may go, and why the rest stays.
package domain

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// idleAfter is how long nothing in a folder may have changed before it can go.
const idleAfter = 3 * 24 * time.Hour

// appMade matches the names the Claude app gives the worktrees it makes. The
// app removes those itself, and their session may belong to another account.
var appMade = regexp.MustCompile(`-[0-9a-fA-F]{6}$`)

var buildNames = []string{"target", "bin", "obj", "node_modules", "build", "dist", ".gradle"}

// Removing ends the name that a folder gets just before its removal, on a system where that
// can stop half-way. What still has such a name was to go.
const Removing = ".qbs-removing"

// Folder is one folder a session may have left: a linked worktree, a folder in
// .claude/worktrees that Git no longer lists, or a session's temp folder.
type Folder struct {
	Path string
	Name string
	// Size is the disk space of everything in it besides Build and Worktrees, or on
	// Windows the size of its files.
	Size  int64
	Build []Build
	// Changed is when something in it last changed.
	Changed time.Time
	// InUse means a running process has its working directory inside or, on Windows,
	// anything in it open, which is not looked into for a folder that stays anyway.
	InUse bool
	// Outside means it is not in the repository's own folder, as with the
	// worktrees Codex makes.
	Outside bool
	// Unlisted means Git no longer lists it as a worktree.
	Unlisted bool
	// Moved means Git still lists it as a worktree, but at another path.
	Moved  bool
	Locked bool
	// UnderWay names the Git operation not finished in it, such as "rebase".
	UnderWay string
	// OnBranch means a local branch holds its commit.
	OnBranch bool
	// Uncommitted is an uncommitted or untracked file, if any.
	Uncommitted string
	// Unique is an ignored file outside Build that is neither a link nor the
	// same as the primary checkout's copy, if any. In an unlisted folder it is
	// any file at all.
	Unique string
	// Nested is another Git repository inside it, if any. In a session's temp
	// folder, where clones may go, it is a worktree of one that is elsewhere.
	Nested string
	// Backs is a worktree elsewhere of a repository in a session's temp folder.
	Backs string
	// Session means it is a session's temp folder.
	Session bool
	// Worktrees are the repository's linked worktrees in a session's temp folder.
	Worktrees []Folder
	// Stays is one of Worktrees that is still there after cleaning, if any.
	Stays string
	// Held says why nothing in the session's temp folder around it may go, if so.
	Held string
	// Unread says why it could not be checked, if it could not.
	Unread string
	// BuildFailed means some of its build output could not be removed.
	BuildFailed bool
}

// SeeUnlisted records a file outside the build output of a folder Git no
// longer lists, where any file but the .git pointer is one to lose.
func (f *Folder) SeeUnlisted(path string) {
	if path != ".git" && f.Unique == "" {
		f.Unique = path
	}
}

// Build is a build output directory.
type Build struct {
	Path string
	Size int64
	// Nested is a Git repository inside it, if any.
	Nested string
}

// File is a file of a linked worktree, outside its build output.
type File struct {
	// Path is relative to the worktree.
	Path string
	// Tracked means Git's index has it, and Watched that git status looks at it.
	Tracked, Watched bool
	// Changed means git status lists it.
	Changed bool
	// Link means it is a symbolic link.
	Link bool
	// Copied asks whether the primary checkout has the same file.
	Copied func() bool
}

// See records what removing the worktree would lose of one of its files.
func (f *Folder) See(file File) {
	switch {
	case file.Path == ".git" || file.Watched || file.Changed: // git status answers for these
	case file.Tracked:
		f.Uncommitted = file.Path // Git was told not to look, so nobody knows
	case file.Link:
	case f.Unique == "" && !file.Copied():
		f.Unique = file.Path
	}
}

// Directory is what decides whether a directory is build output.
type Directory struct {
	Name string
	// Tracked means Git tracks a file in it.
	Tracked bool
	// Untracked means it holds a file that is neither tracked nor ignored.
	Untracked func() (bool, error)
	// Tagged means it carries a CACHEDIR.TAG.
	Tagged bool
	// Ignored asks Git whether it ignores the directory, by its name without Removing.
	Ignored func() (bool, error)
}

// IsBuildOutput reports whether a build can make the directory again.
func (d Directory) IsBuildOutput() (bool, error) {
	name, halfway := strings.CutSuffix(d.Name, Removing)
	if d.Tracked || !d.Tagged && !slices.Contains(buildNames, name) {
		return false, nil
	}
	if halfway {
		return d.Ignored() // Git does not know its files by this name
	}
	if untracked, err := d.Untracked(); err != nil || untracked {
		return false, err
	}
	if d.Tagged {
		return true, nil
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
	case f.Moved:
		return "Git lists it at another path: run git worktree repair"
	case f.InUse:
		return "a running process works in it"
	case now.Sub(f.Changed) < idleAfter:
		return "changed within 3 days"
	case f.Held != "":
		return "its session's temp folder stays: " + f.Held
	}
	return ""
}

// KeepBuild returns why one of the folder's build output directories must
// stay, or "" when it may go.
func (f Folder) KeepBuild(build Build, now time.Time) string {
	if reason := f.KeepAll(now); reason != "" {
		return reason
	}
	if build.Nested != "" {
		return "holds another Git repository: " + build.Nested
	}
	return ""
}

// Keep returns why the folder itself must stay, or "" when it may go.
func (f Folder) Keep(now time.Time) string {
	if reason := f.keep(now); reason != "" || !f.BuildFailed {
		return reason
	}
	return "its build output could not be removed"
}

func (f Folder) keep(now time.Time) string {
	if reason := f.KeepAll(now); reason != "" {
		return reason
	}
	switch {
	case f.Stays != "":
		return "holds a worktree that stays: " + f.Stays
	case f.Session && strings.HasSuffix(f.Name, Removing):
		return "" // the worktrees and repositories in it still name each other by its old name
	case f.Session && f.Nested != "":
		return "holds a worktree of another repository: " + f.Nested
	case f.Session && f.Backs != "":
		return "holds the repository of a worktree elsewhere: " + f.Backs
	case f.Session:
		return ""
	case f.Nested != "":
		return "holds another Git repository: " + f.Nested
	case f.Unlisted && f.Unique != "" && !strings.HasSuffix(f.Name, Removing):
		return "Git no longer lists it, and it holds other files: " + f.Unique
	case f.Unlisted:
		return ""
	case f.Locked:
		return "locked"
	case appMade.MatchString(f.Name):
		return "made by the Claude app: archive its session"
	case f.UnderWay != "":
		return "a " + f.UnderWay + " is under way"
	case f.Uncommitted != "":
		return "uncommitted or untracked file: " + f.Uncommitted
	case !f.OnBranch:
		return "its commit is on no branch"
	case f.Unique != "":
		return "ignored file unlike the primary checkout's: " + f.Unique
	}
	return ""
}
