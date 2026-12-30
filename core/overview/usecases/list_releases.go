package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// ListReleasesUseCase says what of a project went out, and when.
type ListReleasesUseCase struct {
	store    overview.Store
	releases overview.Releases
}

// NewListReleasesUseCase returns the use case over store and releases.
func NewListReleasesUseCase(store overview.Store, releases overview.Releases) ListReleasesUseCase {
	return ListReleasesUseCase{store, releases}
}

// Execute returns the releases of the project called name, or an error matching fs.ErrNotExist.
func (u ListReleasesUseCase) Execute(name string) ([]overview.Release, error) {
	project, err := find(u.store, name)
	if err != nil {
		return nil, err
	}
	return u.releases.Releases(project)
}
