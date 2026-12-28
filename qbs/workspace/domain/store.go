// Package domain holds the workspace rules on paths and text, and what the
// use cases need from the outside: Git, the templates, the harnesses' files,
// the skill directories and the files they read and write.
package domain

import "io/fs"

// Store reads and writes local files. Errors for a missing path match
// fs.ErrNotExist.
type Store interface {
	// Stat describes path, following symbolic links and Windows junctions.
	Stat(path string) (fs.FileInfo, error)
	// Lstat describes path itself, without following a link. A junction is
	// irregular, not a symbolic link.
	Lstat(path string) (fs.FileInfo, error)
	// Resolve returns the real path of path, with every symbolic link in it
	// followed. On Windows it does not follow a junction.
	Resolve(path string) (string, error)
	// SameFile reports whether a and b open the same file or folder.
	SameFile(a, b string) (bool, error)
	Read(path string) ([]byte, error)
	// Write replaces the file at path with data, creating its directory.
	Write(path string, data []byte) error
	// MkdirAll creates the directory path and any missing parents.
	MkdirAll(path string) error
	Remove(path string) error
}
