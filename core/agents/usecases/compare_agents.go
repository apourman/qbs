package usecases

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	agents "github.com/apourman/qbs/core/agents/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// CompareAgentsUseCase compares the installed agents with the built-in ones.
type CompareAgentsUseCase struct {
	catalog agents.BuiltinCatalog
	dirs    agents.HarnessDirs
	store   agents.Store
}

// NewCompareAgentsUseCase returns the use case over catalog, dirs and store.
func NewCompareAgentsUseCase(catalog agents.BuiltinCatalog, dirs agents.HarnessDirs, store agents.Store) CompareAgentsUseCase {
	return CompareAgentsUseCase{catalog, dirs, store}
}

// Execute changes no file. A file under an agent's name that qbs did not generate is the
// user's, and says nothing.
func (u CompareAgentsUseCase) Execute() (shared.Part, error) {
	catalog, err := u.catalog.Load()
	if err != nil {
		return shared.Part{}, err
	}
	dirs, err := u.dirs.Dirs()
	if err != nil {
		return shared.Part{}, err
	}
	files, retired, err := agents.Targets(catalog, dirs)
	if err != nil {
		return shared.Part{}, err
	}
	installed, differs := false, false
	for _, f := range files {
		current, err := u.store.Read(f.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			differs = true
		case errors.Is(err, agents.ErrNotRegular):
		case err != nil:
			return shared.Part{}, fmt.Errorf("inspect agent target %s: %w", f.Path, err)
		case agents.IsGenerated(current):
			installed = true
			differs = differs || !bytes.Equal(current, f.Data)
		}
	}
	for _, path := range retired {
		if current, err := u.store.Read(path); err == nil && agents.IsGenerated(current) {
			installed, differs = true, true
		}
	}
	return shared.Part{Installed: installed, Behind: installed && differs}, nil
}
