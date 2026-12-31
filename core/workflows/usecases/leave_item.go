package usecases

import (
	"errors"
	"time"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// GiveUpItem ends an item on the list of a project's chat.
type GiveUpItem interface {
	Execute(in workers.GiveUpItemInput) (refusal string, err error)
}

// LeaveItemUseCase has a project's chat leave an item of its list that it cannot have built.
type LeaveItemUseCase struct {
	giveUpItem GiveUpItem
	addToItem  AddToItem
	updateItem UpdateItem
}

// NewLeaveItemUseCase returns the use case for the backlog that updateItem changes.
func NewLeaveItemUseCase(giveUpItem GiveUpItem, addToItem AddToItem, updateItem UpdateItem) LeaveItemUseCase {
	return LeaveItemUseCase{giveUpItem, addToItem, updateItem}
}

// Execute writes why at the end of the item, which is open again for whoever takes it up next.
func (u LeaveItemUseCase) Execute(in workers.GiveUpItemInput) (refusal string, err error) {
	if refusal, err = u.giveUpItem.Execute(in); err != nil || refusal != "" {
		return refusal, err
	}
	return "", reopen(u.addToItem, u.updateItem, in.Item, "## Not built ("+time.Now().Format(time.DateOnly)+")\n\n"+lanes.WithoutPictures(in.Why))
}

// reopen ends an item that is not built with text.
func reopen(addToItem AddToItem, updateItem UpdateItem, item, text string) error {
	_, err := addToItem.Execute(items.AddToItemInput{ID: item, Text: text})
	_, problem := updateItem.Execute(items.UpdateItemInput{ID: item, Changes: backlog.Item{"status": "open"}})
	return errors.Join(err, problem)
}
