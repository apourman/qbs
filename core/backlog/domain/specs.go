package domain

import "io/fs"

// Specs keeps the specs that items' areas name.
type Specs interface {
	// List returns the areas that have one.
	List() []string
	// Open returns the spec of area, or an error matching fs.ErrNotExist.
	Open(area string) (fs.File, error)
}
