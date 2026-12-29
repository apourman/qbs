package usecases

import (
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

// Execute changes no file.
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
	return agents.Compare(u.store, files, retired)
}
