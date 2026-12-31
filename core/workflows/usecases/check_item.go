package usecases

import (
	"errors"
	"time"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// ConfirmCheck takes the user's word that they checked what a worker could not.
type ConfirmCheck interface {
	Execute(in workers.ConfirmCheckInput) (*lanes.WorkDone, error)
}

// CheckItemUseCase runs when the user says that they checked an item. Nothing but their own
// click may run it.
type CheckItemUseCase struct {
	confirmCheck ConfirmCheck
	addToItem    AddToItem
	updateItem   UpdateItem
	remindOfList RemindOfList
}

// NewCheckItemUseCase returns the use case for the backlog that updateItem changes.
func NewCheckItemUseCase(confirmCheck ConfirmCheck, addToItem AddToItem, updateItem UpdateItem, remindOfList RemindOfList) CheckItemUseCase {
	return CheckItemUseCase{confirmCheck, addToItem, updateItem, remindOfList}
}

// Execute marks the item as done when its work is in the project too. The items that waited for it
// can then be built.
func (u CheckItemUseCase) Execute(in workers.ConfirmCheckInput) error {
	done, err := u.confirmCheck.Execute(in)
	if err != nil || done == nil {
		return err
	}
	_, err = u.addToItem.Execute(items.AddToItemInput{ID: done.Item, Text: "You checked what was left on " + time.Now().Format(time.DateOnly) + "."})
	_, problem := u.updateItem.Execute(items.UpdateItemInput{ID: done.Item, Changes: backlog.Item{"status": "done"}})
	return errors.Join(err, problem, u.remindOfList.Execute(in.Project))
}
