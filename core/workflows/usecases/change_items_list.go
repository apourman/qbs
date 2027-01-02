package usecases

import (
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// ChangeList changes the list that a project's chat works through.
type ChangeList interface {
	Execute(in workers.ChangeListInput) (left string, ended *lanes.WorkerEnded, err error)
}

// ChangeItemsListUseCase changes that list as the user says, with what that means for the items.
type ChangeItemsListUseCase struct {
	changeList ChangeList
	listItems  ListItems
	addToItem  AddToItem
	updateItem UpdateItem
}

// NewChangeItemsListUseCase returns the use case for the backlog that updateItem changes.
func NewChangeItemsListUseCase(changeList ChangeList, listItems ListItems, addToItem AddToItem, updateItem UpdateItem) ChangeItemsListUseCase {
	return ChangeItemsListUseCase{changeList, listItems, addToItem, updateItem}
}

// Execute has an item that was taken out half done say so and be open again, and one whose worker
// waited for an answer with nothing made just open again.
func (u ChangeItemsListUseCase) Execute(in workers.ChangeListInput) error {
	left, ended, err := u.changeList.Execute(in)
	switch {
	case err != nil:
		return err
	case ended != nil:
		return openAgain(u.listItems, u.updateItem, ended.Item)
	case left == "":
		return nil
	}
	return reopen(u.addToItem, u.updateItem, in.Item, "## Taken out of the list ("+time.Now().Format(time.DateOnly)+")\n\nYou took this out before it was done. What worker "+left+" made for it is kept and is not in the project.")
}
