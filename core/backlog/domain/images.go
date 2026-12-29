package domain

import "io/fs"

// Images keeps the images that items embed as assets/<name>.
type Images interface {
	// Open returns the image called name, or an error matching fs.ErrNotExist.
	Open(name string) (fs.File, error)
}
