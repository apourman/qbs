package usecases

import (
	"fmt"
	"io/fs"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// ReadItemInput names an item in a project.
type ReadItemInput struct{ Project, ID string }

// ReadItemUseCase returns one backlog item with its text.
type ReadItemUseCase struct {
	store overview.Store
	work  overview.Work
}

// NewReadItemUseCase returns the use case over store and work.
func NewReadItemUseCase(store overview.Store, work overview.Work) ReadItemUseCase {
	return ReadItemUseCase{store, work}
}

// Execute returns the item, or an error matching fs.ErrNotExist.
func (u ReadItemUseCase) Execute(input ReadItemInput) (overview.Item, error) {
	projects, err := u.store.Projects()
	if err != nil {
		return overview.Item{}, err
	}
	project, err := overview.Find(projects, input.Project)
	if err != nil {
		return overview.Item{}, err
	}
	items, err := u.work.Items(project)
	for _, item := range items {
		if item.ID == input.ID {
			return item, nil
		}
	}
	if err != nil { // which may be about this one
		return overview.Item{}, err
	}
	return overview.Item{}, fmt.Errorf("item %q: %w", input.ID, fs.ErrNotExist)
}
