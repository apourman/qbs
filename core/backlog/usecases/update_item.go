package usecases

import (
	"errors"
	"io/fs"

	backlog "github.com/apourman/qbs/core/backlog/domain"
)

// UpdateItemInput is what to change in which item.
type UpdateItemInput struct {
	ID string
	// Changes holds only the keys to set. Its "version", when there is one, is the
	// version they were made from.
	Changes backlog.Item
}

// UpdateItemResult is the item as saved, or why it was not.
type UpdateItemResult struct {
	Item    backlog.Item
	Refusal backlog.Refusal
}

// UpdateItemUseCase edits an item.
type UpdateItemUseCase struct{ store backlog.Store }

// NewUpdateItemUseCase returns the use case over store.
func NewUpdateItemUseCase(store backlog.Store) UpdateItemUseCase {
	return UpdateItemUseCase{store}
}

// Execute refuses an unknown item, and changes made from a stale copy.
func (u UpdateItemUseCase) Execute(in UpdateItemInput) (UpdateItemResult, error) {
	item, err := u.store.Get(in.ID)
	if errors.Is(err, fs.ErrNotExist) {
		return UpdateItemResult{Refusal: backlog.Unknown}, nil
	}
	if err != nil {
		return UpdateItemResult{}, err
	}
	if refusal := item.Change(in.Changes); refusal != "" {
		return UpdateItemResult{Refusal: refusal}, nil
	}
	item, err = u.store.Put(item)
	if errors.Is(err, fs.ErrNotExist) { // gone since it was read
		return UpdateItemResult{Refusal: backlog.Unknown}, nil
	}
	return UpdateItemResult{Item: item}, err
}
