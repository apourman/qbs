package usecases

import (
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
	updateItem   UpdateItem
}

// NewCheckItemUseCase returns the use case for the backlog that updateItem changes.
func NewCheckItemUseCase(confirmCheck ConfirmCheck, updateItem UpdateItem) CheckItemUseCase {
	return CheckItemUseCase{confirmCheck, updateItem}
}

// Execute marks the item as done when its work is in the project too.
func (u CheckItemUseCase) Execute(in workers.ConfirmCheckInput) error {
	done, err := u.confirmCheck.Execute(in)
	if err != nil || done == nil {
		return err
	}
	_, err = u.updateItem.Execute(items.UpdateItemInput{ID: done.Item, Changes: backlog.Item{"status": "done"}})
	return err
}
