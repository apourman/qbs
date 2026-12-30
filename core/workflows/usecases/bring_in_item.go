package usecases

import (
	"context"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// BringInWork puts what a worker made in its project.
type BringInWork interface {
	Execute(ctx context.Context, in workers.BringInWorkInput) (workers.BroughtInWork, error)
}

// BringInItemUseCase brings in the work on an item, which is done with that unless something
// is left for the user to check.
type BringInItemUseCase struct {
	bringInWork BringInWork
	updateItem  UpdateItem
}

// NewBringInItemUseCase returns the use case for the backlog that updateItem changes.
func NewBringInItemUseCase(bringInWork BringInWork, updateItem UpdateItem) BringInItemUseCase {
	return BringInItemUseCase{bringInWork, updateItem}
}

// Execute says what came of it.
func (u BringInItemUseCase) Execute(ctx context.Context, in workers.BringInWorkInput) (lanes.Merged, error) {
	brought, err := u.bringInWork.Execute(ctx, in)
	if err != nil || brought.Done == nil {
		return brought.Merged, err
	}
	_, err = u.updateItem.Execute(items.UpdateItemInput{ID: brought.Done.Item, Changes: backlog.Item{"status": "done"}})
	return brought.Merged, err
}
