// Package usecases holds the backlog use cases: list, create and update items
// kept in a Store.
package usecases

import (
	"errors"
	"maps"

	backlog "github.com/apourman/qbs/qbs/backlog/domain"
)

// ErrConflict refuses a save made from a copy older than the stored item.
var ErrConflict = errors.New("this item changed since you opened it; copy your edits, reload, and save again")

// Service runs the use cases against a Store.
type Service struct{ Store backlog.Store }

// List returns every item, marked with what it waits on. When some cannot be read, it
// returns the rest with an error naming them.
func (s Service) List() ([]backlog.Item, error) {
	items, err := s.Store.List()
	backlog.MarkWaiting(items)
	return items, err
}

// Create adds a new item; it needs a title.
func (s Service) Create(item backlog.Item) (backlog.Item, error) {
	item, err := backlog.New(item)
	if err != nil {
		return nil, err
	}
	return s.Store.Add(item)
}

// Update applies changes to item id. A changes["version"] older than the
// stored item's fails with ErrConflict, so newer edits are not overwritten.
func (s Service) Update(id string, changes backlog.Item) (backlog.Item, error) {
	item, err := s.Store.Get(id)
	if err != nil {
		return nil, err
	}
	if v := changes["version"]; v != "" && v != item["version"] {
		return nil, ErrConflict
	}
	maps.Copy(item, changes)
	item["id"] = id
	return s.Store.Put(item)
}
