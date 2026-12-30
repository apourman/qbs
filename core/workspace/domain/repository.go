package domain

import "path/filepath"

// Repository is a Git repository: its worktree root and the Git directory
// its linked worktrees share.
type Repository struct {
	Root      string
	CommonDir string
}

// PrimaryRoot is the root of the primary checkout, or the worktree's own root
// when the shared Git directory is not one's .git.
func (r Repository) PrimaryRoot() string {
	if filepath.Base(r.CommonDir) == ".git" {
		return filepath.Dir(r.CommonDir)
	}
	return r.Root
}

// Git finds repositories and what they track.
type Git interface {
	// Detect finds the repository holding dir.
	Detect(dir string) (Repository, error)
	// Tracked returns which of paths Git already tracks in the repository at
	// root.
	Tracked(root string, paths ...string) ([]string, error)
}
