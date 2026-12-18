// Package domain holds what the workspace use cases need from the outside:
// the Git repository they work in and the files they read and write.
package domain

import "io/fs"

// Repository is a Git repository: its worktree root and the Git directory
// its linked worktrees share.
type Repository struct {
	Root      string
	CommonDir string
}

// Store reads and writes local files. Errors for a missing path match
// fs.ErrNotExist.
type Store interface {
	// Stat describes path, following symbolic links.
	Stat(path string) (fs.FileInfo, error)
	// Lstat describes path itself, without following a symbolic link.
	Lstat(path string) (fs.FileInfo, error)
	Read(path string) ([]byte, error)
	// Write replaces the file at path with data, creating its directory.
	Write(path string, data []byte) error
	// MkdirAll creates the directory path and any missing parents.
	MkdirAll(path string) error
	Remove(path string) error
}
