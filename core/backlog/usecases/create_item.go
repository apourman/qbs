package usecases

import backlog "github.com/apourman/qbs/core/backlog/domain"

// CreateItemResult is the new item, or why there is none.
type CreateItemResult struct {
	Item    backlog.Item
	Refusal backlog.Refusal
}

// CreateItemUseCase adds an item to a backlog.
type CreateItemUseCase struct{ store backlog.Store }

// NewCreateItemUseCase returns the use case over store.
func NewCreateItemUseCase(store backlog.Store) CreateItemUseCase {
	return CreateItemUseCase{store}
}

// Execute saves item under the next free number. It refuses one without a title.
func (u CreateItemUseCase) Execute(item backlog.Item) (CreateItemResult, error) {
	item, refusal := backlog.New(item)
	if refusal != "" {
		return CreateItemResult{Refusal: refusal}, nil
	}
	item, err := u.store.Add(item)
	return CreateItemResult{Item: item}, err
}
