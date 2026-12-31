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
	listItems  ListItems
	addToItem  AddToItem
	updateItem UpdateItem
}

// NewLeaveItemUseCase returns the use case for the backlog that listItems reads.
func NewLeaveItemUseCase(giveUpItem GiveUpItem, listItems ListItems, addToItem AddToItem, updateItem UpdateItem) LeaveItemUseCase {
	return LeaveItemUseCase{giveUpItem, listItems, addToItem, updateItem}
}

// Execute writes why at the end of the item, which is open again for whoever takes it up next.
func (u LeaveItemUseCase) Execute(in workers.GiveUpItemInput) (refusal string, err error) {
	if refusal, err = u.giveUpItem.Execute(in); err != nil || refusal != "" {
		return refusal, err
	}
	_, err = u.addToItem.Execute(items.AddToItemInput{ID: in.Item, Text: "## Not built (" + time.Now().Format(time.DateOnly) + ")\n\n" + lanes.WithoutPictures(in.Why)})
	list, problem := u.listItems.Execute()
	for _, item := range list {
		if item["id"] == in.Item && item.BeingBuilt() {
			_, problem = u.updateItem.Execute(items.UpdateItemInput{ID: in.Item, Changes: backlog.Item{"status": "open"}})
		}
	}
	return "", errors.Join(err, problem)
}
