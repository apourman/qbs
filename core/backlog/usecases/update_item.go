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
	// Text is a whole file that takes the item's place, in place of Changes.
	Text string
}

// UpdateItemResult is the item as saved, or why it was not.
type UpdateItemResult struct {
	Item    backlog.Item
	Refusal backlog.Refusal
}

// UpdateItemUseCase edits an item. Every way to change its status goes
// through it.
type UpdateItemUseCase struct {
	store   backlog.Store
	askLane backlog.AskLane
}

// NewUpdateItemUseCase returns the use case over store, whose items askLane knows.
func NewUpdateItemUseCase(store backlog.Store, askLane backlog.AskLane) UpdateItemUseCase {
	return UpdateItemUseCase{store, askLane}
}

// Execute refuses an unknown item, changes made from a stale copy, and to mark one as done
// that its lane is not done with, whoever asks.
func (u UpdateItemUseCase) Execute(in UpdateItemInput) (UpdateItemResult, error) {
	item, err := u.store.Get(in.ID)
	if errors.Is(err, fs.ErrNotExist) {
		return UpdateItemResult{Refusal: backlog.Unknown}, nil
	}
	if err != nil {
		return UpdateItemResult{}, err
	}
	was := item.Done()
	change := func() backlog.Refusal { return item.Change(in.Changes) }
	if in.Text != "" {
		change = func() backlog.Refusal { return item.Put(u.store.Read(in.Text)) }
	}
	if refusal := change(); refusal != "" {
		return UpdateItemResult{Refusal: refusal}, nil
	}
	if item.Done() && !was {
		if refusal, err := u.askLane.Execute(in.ID); err != nil || refusal != "" {
			return UpdateItemResult{Refusal: refusal}, err
		}
	}
	item, err = u.store.Put(item)
	if errors.Is(err, fs.ErrNotExist) { // gone since it was read
		return UpdateItemResult{Refusal: backlog.Unknown}, nil
	}
	return UpdateItemResult{Item: item}, err
}
