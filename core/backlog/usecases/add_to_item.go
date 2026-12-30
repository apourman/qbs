package usecases

import (
	"errors"
	"io/fs"
	"strings"

	backlog "github.com/apourman/qbs/core/backlog/domain"
)

// AddToItemInput is text for the end of an item.
type AddToItemInput struct{ ID, Text string }

// AddToItemUseCase adds text to an item. What is in it stays as it is.
type AddToItemUseCase struct{ store backlog.Store }

// NewAddToItemUseCase returns the use case over store.
func NewAddToItemUseCase(store backlog.Store) AddToItemUseCase { return AddToItemUseCase{store} }

// Execute refuses an item that is not there.
func (u AddToItemUseCase) Execute(in AddToItemInput) (backlog.Refusal, error) {
	item, err := u.store.Get(in.ID)
	if err == nil {
		item["body"] = strings.TrimSpace(item["body"] + "\n\n" + strings.TrimSpace(in.Text))
		_, err = u.store.Put(item)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return backlog.Unknown, nil
	}
	return "", err
}
