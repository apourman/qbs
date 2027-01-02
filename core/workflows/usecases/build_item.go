package usecases

import (
	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// RunWorker has a worker do its work.
type RunWorker interface {
	Execute(in workers.RunWorkerInput) (*lanes.WorkerEnded, error)
}

// BuildItemUseCase has a worker build the item it was given.
type BuildItemUseCase struct {
	runWorker  RunWorker
	listItems  ListItems
	updateItem UpdateItem
}

// NewBuildItemUseCase returns the use case for the backlog that listItems reads.
func NewBuildItemUseCase(runWorker RunWorker, listItems ListItems, updateItem UpdateItem) BuildItemUseCase {
	return BuildItemUseCase{runWorker, listItems, updateItem}
}

// Execute takes as long as the worker does. When nothing came of it, the item is open again,
// unless the user changed that meanwhile.
func (u BuildItemUseCase) Execute(in workers.RunWorkerInput) error {
	ended, err := u.runWorker.Execute(in)
	if err != nil || ended == nil {
		return err
	}
	return openAgain(u.listItems, u.updateItem, ended.Item)
}

// openAgain has the item called id be open again, unless it is not being built any more.
func openAgain(listItems ListItems, updateItem UpdateItem, id string) error {
	list, err := listItems.Execute()
	for _, item := range list {
		if item["id"] == id && item.BeingBuilt() {
			_, err := updateItem.Execute(items.UpdateItemInput{ID: id, Changes: backlog.Item{"status": "open"}})
			return err
		}
	}
	return err
}
