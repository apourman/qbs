package domain

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Compare says whether the agents of files are installed, and whether installing them again
// would change any of them or remove a retired one. It changes no file. A file under an
// agent's name that qbs did not generate is the user's, and says nothing.
func Compare(store Store, files []File, retired []string) (shared.Part, error) {
	installed, differs := false, false
	for _, f := range files {
		current, err := store.Read(f.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			differs = true
		case errors.Is(err, ErrNotRegular):
		case err != nil:
			return shared.Part{}, fmt.Errorf("inspect agent target %s: %w", f.Path, err)
		case IsGenerated(current):
			installed = true
			differs = differs || !bytes.Equal(current, f.Data)
		}
	}
	for _, path := range retired {
		if current, err := store.Read(path); err == nil && IsGenerated(current) {
			installed, differs = true, true
		}
	}
	return shared.Part{Installed: installed, Behind: installed && differs}, nil
}
