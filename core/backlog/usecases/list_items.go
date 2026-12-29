// Package usecases holds the backlog use cases: list, create and update items, and
// read the specs and images they point to.
package usecases

import backlog "github.com/apourman/qbs/core/backlog/domain"

// ListItemsUseCase shows a project's whole backlog.
type ListItemsUseCase struct{ store backlog.Store }

// NewListItemsUseCase returns the use case over store.
func NewListItemsUseCase(store backlog.Store) ListItemsUseCase {
	return ListItemsUseCase{store}
}

// Execute returns every item, marked with what it waits on. When some cannot be read,
// it returns the rest with an error naming them.
func (u ListItemsUseCase) Execute() ([]backlog.Item, error) {
	items, err := u.store.List()
	backlog.MarkWaiting(items)
	return items, err
}
