package domain

// Store reaches the folders sessions left in one Git repository.
type Store interface {
	// Folders returns the paths of the repository's linked worktrees and of
	// the folders in .claude/worktrees that Git no longer lists.
	Folders() ([]string, error)
	// Inspect describes the folder at path. What it cannot read it reports in
	// Folder.Unread.
	Inspect(path string) Folder
	// RemoveDirectory deletes a directory and everything in it.
	RemoveDirectory(path string) error
	// RemoveWorktree has Git remove a linked worktree, which Git refuses when
	// it holds uncommitted or untracked files. Its branch stays.
	RemoveWorktree(path string) error
}
