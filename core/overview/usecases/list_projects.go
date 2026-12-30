package usecases

import (
	"slices"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// ListProjectsUseCase names the projects that are on the list.
type ListProjectsUseCase struct{ store overview.Store }

// NewListProjectsUseCase returns the use case over store.
func NewListProjectsUseCase(store overview.Store) ListProjectsUseCase {
	return ListProjectsUseCase{store}
}

// Execute returns the projects that the user did not remove.
func (u ListProjectsUseCase) Execute() ([]overview.Project, error) {
	projects, err := u.store.Projects()
	return slices.DeleteFunc(projects, func(p overview.Project) bool { return p.Removed }), err
}
