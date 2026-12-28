// Package data holds what the features share that read a project's files.
package data

import (
	"errors"
	"fmt"
	"io"
)

const (
	maxFile = 4 << 20
	maxAll  = 64 << 20
)

// ErrFull says that an Allowance is used up, so there is no use in reading on.
var ErrFull = errors.New("qbs reads up to 64 MB of these files")

// Allowance limits how much of one project's files is held in memory, since a project
// can come from someone else. Its zero value has all of it left.
type Allowance struct{ used int }

// Read reads file, or says that the one called name is left out and why.
func (a *Allowance) Read(name string, file io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s: %w", name, err)
	case len(data) > maxFile:
		return nil, fmt.Errorf("%s is larger than 4 MB, so it is left out", name)
	case a.used+len(data) > maxAll:
		return nil, fmt.Errorf("%w, so %s and those after it are left out", ErrFull, name)
	}
	a.used += len(data)
	return data, nil
}
