package usecases

import (
	"fmt"
	"strconv"
	"strings"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

type (
	// UpdateItem changes a backlog item.
	UpdateItem interface {
		Execute(in items.UpdateItemInput) (items.UpdateItemResult, error)
	}
	// StartWorker asks for a worker.
	StartWorker interface {
		Execute(in workers.StartWorkerInput) (workers.StartWorkerResult, error)
	}
)

// GiveItemToWorkerInput names an item of a project's backlog.
type GiveItemToWorkerInput struct {
	Project lanes.Project
	Item    string
}

// GivenItem is the worker's ID, or why there is none.
type GivenItem struct{ Worker, Refusal string }

// GiveItemToWorkerUseCase gives a backlog item to a worker. BuildItemUseCase then has it built.
type GiveItemToWorkerUseCase struct {
	listItems   ListItems
	startWorker StartWorker
	updateItem  UpdateItem
}

// NewGiveItemToWorkerUseCase returns the use case for the backlog that listItems reads.
func NewGiveItemToWorkerUseCase(listItems ListItems, startWorker StartWorker, updateItem UpdateItem) GiveItemToWorkerUseCase {
	return GiveItemToWorkerUseCase{listItems, startWorker, updateItem}
}

// Execute starts the worker and then marks the item as being worked on.
func (u GiveItemToWorkerUseCase) Execute(in GiveItemToWorkerInput) (GivenItem, error) {
	list, err := u.listItems.Execute()
	var item backlog.Item
	for _, one := range list {
		if one["id"] == in.Item {
			item = one
		}
	}
	switch {
	case item == nil && err != nil:
		return GivenItem{}, err
	case item == nil:
		return GivenItem{Refusal: "This item is not there any more."}, nil
	case item["status"] == "done" || item["status"] == "dropped":
		return GivenItem{Refusal: "This item is " + item["status"] + ". Open it again first."}, nil
	}
	title := item["title"]
	if plain, err := strconv.Unquote(title); err == nil {
		title = plain
	}
	number, _, _ := strings.Cut(item["id"], "-")
	task := fmt.Sprintf("# %s\n\nItem %s of the project's backlog.\n\n%s", title, number, item["body"])
	started, err := u.startWorker.Execute(workers.StartWorkerInput{Project: in.Project, Item: in.Item, Title: title, Task: task})
	if err != nil || started.Refusal != "" {
		return GivenItem{Refusal: started.Refusal}, err
	}
	// The worker is at it, whatever becomes of the mark.
	_, err = u.updateItem.Execute(items.UpdateItemInput{ID: in.Item, Changes: backlog.Item{"status": "doing"}})
	return GivenItem{Worker: started.Worker.ID}, err
}
