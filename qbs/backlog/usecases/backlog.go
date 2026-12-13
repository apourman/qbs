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

// Store keeps backlog items.
type Store interface {
	// List returns every item.
	List() ([]backlog.Item, error)
	// Get returns the item with id, or an error matching fs.ErrNotExist.
	Get(id string) (backlog.Item, error)
	// Put saves item under its id and returns it with its new version.
	Put(item backlog.Item) (backlog.Item, error)
	// Add saves item under the next free number and returns it with its id
	// and version. Concurrent adds never share a number.
	Add(item backlog.Item) (backlog.Item, error)
}

// Service runs the use cases against a Store.
type Service struct{ Store Store }

// List returns every item.
func (s Service) List() ([]backlog.Item, error) { return s.Store.List() }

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
