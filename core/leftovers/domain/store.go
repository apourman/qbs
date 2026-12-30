package domain

import shared "github.com/apourman/qbs/core/shared/domain"

// FindNotes says where the notes of the project whose primary checkout is at root are,
// which another feature decides.
type FindNotes interface {
	Execute(root string) (shared.Notes, error)
}

// Store reaches the folders sessions left in one Git repository.
type Store interface {
	// Folders returns the paths of the repository's linked worktrees, of the
	// folders in .claude/worktrees that Git no longer lists, and of its
	// sessions' temp folders. It leaves out a worktree in a temp folder.
	Folders() ([]string, error)
	// Inspect describes the folder at path, with the worktrees in a session's
	// temp folder. What it cannot read it reports in Folder.Unread.
	Inspect(path string) Folder
	// RemoveDirectory deletes a directory and everything in it.
	RemoveDirectory(path string) error
	// RemoveWorktree has Git remove a linked worktree, which Git refuses when
	// it holds uncommitted or untracked files. Its branch stays.
	RemoveWorktree(path string) error
}
