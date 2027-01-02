package data

import (
	"errors"
	"fmt"
	"io"

	shared "github.com/apourman/qbs/core/shared/domain"
)

const maxAll = 64 << 20

// ErrFull says that an Allowance is used up, so there is no use in reading on.
var ErrFull = errors.New("qbs reads up to 64 MB of these files")

// Allowance limits how much of one project's files is held in memory, since a project
// can come from someone else. Its zero value has all of it left.
type Allowance struct{ used int }

// Read reads file, or says that the one called name is left out and why.
func (a *Allowance) Read(name string, file io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, shared.MaxFile+1))
	// What was read counts, also when the file is refused.
	a.used += len(data)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s: %w", name, err)
	case a.used > maxAll:
		return nil, fmt.Errorf("%w, so %s and those after it are left out", ErrFull, name)
	case len(data) > shared.MaxFile:
		return nil, fmt.Errorf("%s is larger than 4 MB, so it is left out", name)
	}
	return data, nil
}
