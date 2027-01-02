package usecases

import (
	"context"
	"errors"
	"time"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// BringInWork puts what a worker made in its project.
type BringInWork interface {
	Execute(ctx context.Context, in workers.BringInWorkInput) (workers.BroughtInWork, error)
}

type (
	// AddToItem adds text at the end of a backlog item.
	AddToItem interface {
		Execute(in items.AddToItemInput) (backlog.Refusal, error)
	}
	// RemindOfList has a project's chat go on with its list when it can now.
	RemindOfList interface {
		Execute(project lanes.Project) error
	}
)

// BringInItemUseCase brings in the work on an item, which is done with that unless something
// is left for the user to check.
type BringInItemUseCase struct {
	bringInWork  BringInWork
	addToItem    AddToItem
	updateItem   UpdateItem
	remindOfList RemindOfList
}

// NewBringInItemUseCase returns the use case for the backlog that updateItem changes.
func NewBringInItemUseCase(bringInWork BringInWork, addToItem AddToItem, updateItem UpdateItem, remindOfList RemindOfList) BringInItemUseCase {
	return BringInItemUseCase{bringInWork, addToItem, updateItem, remindOfList}
}

// Execute says what came of it, in the item too.
func (u BringInItemUseCase) Execute(ctx context.Context, in workers.BringInWorkInput) (workers.BroughtInWork, error) {
	brought, err := u.bringInWork.Execute(ctx, in)
	if err != nil || brought.Worker.Item == "" {
		return brought, err
	}
	// The work is in the project, whatever becomes of its item.
	_, err = u.addToItem.Execute(items.AddToItemInput{ID: brought.Worker.Item, Text: brought.Worker.Ending(time.Now())})
	if brought.Done != nil {
		_, problem := u.updateItem.Execute(items.UpdateItemInput{ID: brought.Done.Item, Changes: backlog.Item{"status": "done"}})
		err = errors.Join(err, problem)
	}
	if !in.ByChat {
		err = errors.Join(err, u.remindOfList.Execute(in.Project))
	}
	return brought, err
}
