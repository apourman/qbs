package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// RemoveProjectUseCase takes a project off the list. Its files stay as they are.
type RemoveProjectUseCase struct{ store overview.Store }

// NewRemoveProjectUseCase returns the use case over store.
func NewRemoveProjectUseCase(store overview.Store) RemoveProjectUseCase {
	return RemoveProjectUseCase{store}
}

// Execute removes the project called name, or returns an error matching fs.ErrNotExist.
func (u RemoveProjectUseCase) Execute(name string) error {
	projects, err := u.store.Projects()
	if err != nil {
		return err
	}
	if _, err := overview.Find(projects, name); err != nil {
		return err
	}
	return u.store.Remove(name)
}
