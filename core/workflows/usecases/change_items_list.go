package usecases

import (
	"time"

	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// ChangeList changes the list that a project's chat works through.
type ChangeList interface {
	Execute(in workers.ChangeListInput) (left string, err error)
}

// ChangeItemsListUseCase changes that list as the user says, with what that means for the items.
type ChangeItemsListUseCase struct {
	changeList ChangeList
	addToItem  AddToItem
	updateItem UpdateItem
}

// NewChangeItemsListUseCase returns the use case for the backlog that updateItem changes.
func NewChangeItemsListUseCase(changeList ChangeList, addToItem AddToItem, updateItem UpdateItem) ChangeItemsListUseCase {
	return ChangeItemsListUseCase{changeList, addToItem, updateItem}
}

// Execute has an item that was taken out half done say so and be open again.
func (u ChangeItemsListUseCase) Execute(in workers.ChangeListInput) error {
	left, err := u.changeList.Execute(in)
	if err != nil || left == "" {
		return err
	}
	return reopen(u.addToItem, u.updateItem, in.Item, "## Taken out of the list ("+time.Now().Format(time.DateOnly)+")\n\nYou took this out before it was done. What worker "+left+" made for it is kept and is not in the project.")
}
