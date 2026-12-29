package domain

import "errors"

// ErrNotRegular is what a Store returns for a path that holds something
// other than a regular file.
var ErrNotRegular = errors.New("not a regular file")

// BuiltinCatalog holds the agents this release ships.
type BuiltinCatalog interface {
	Load() (Catalog, error)
}

// HarnessDirs finds where each harness keeps its user's agents.
type HarnessDirs interface {
	Dirs() (map[Harness]string, error)
}

// Store reads and writes agent files.
type Store interface {
	// Read returns the regular file at path, or an error matching
	// fs.ErrNotExist or ErrNotRegular.
	Read(path string) ([]byte, error)
	// Write replaces the file at path with data, creating its directory.
	Write(path string, data []byte) error
	// Remove deletes the file at path.
	Remove(path string) error
}
