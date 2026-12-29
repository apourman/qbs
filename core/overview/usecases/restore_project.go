package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// RestoreProjectUseCase puts a removed project back on the list.
type RestoreProjectUseCase struct{ store overview.Store }

// NewRestoreProjectUseCase returns the use case over store.
func NewRestoreProjectUseCase(store overview.Store) RestoreProjectUseCase {
	return RestoreProjectUseCase{store}
}

// Execute does nothing for a name that is not removed.
func (u RestoreProjectUseCase) Execute(name string) error { return u.store.Restore(name) }
