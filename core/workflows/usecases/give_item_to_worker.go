package usecases

import (
	"fmt"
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
	// BuildItem has an item built, which takes as long as that does.
	BuildItem interface {
		Execute(in workers.RunWorkerInput) error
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
	// More is what the project's chat adds to the item, Model the one to use, and ByChat says
	// that it is the chat that gives it.
	More, Model string
	ByChat      bool
	// Touches names the files and folders that it is to change, as the chat expects.
	Touches []string
}

// GivenItem is the worker's ID, or why there is none.
type GivenItem struct{ Worker, Refusal string }

// GiveItemToWorkerUseCase gives a backlog item to a worker and then has it built.
type GiveItemToWorkerUseCase struct {
	listItems   ListItems
	startWorker StartWorker
	updateItem  UpdateItem
	buildItem   BuildItem
	// later runs what goes on after Execute returned.
	later func(run func() error)
}

// NewGiveItemToWorkerUseCase returns the use case for the backlog that listItems reads.
func NewGiveItemToWorkerUseCase(listItems ListItems, startWorker StartWorker, updateItem UpdateItem, buildItem BuildItem, later func(run func() error)) GiveItemToWorkerUseCase {
	return GiveItemToWorkerUseCase{listItems, startWorker, updateItem, buildItem, later}
}

// Execute starts the worker, marks the item as being worked on and leaves it to be built.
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
	case item.Closed():
		return GivenItem{Refusal: "This item is " + item["status"] + ". Open it again first."}, nil
	}
	title := item.Title()
	number, _, _ := strings.Cut(item["id"], "-")
	task := fmt.Sprintf("# %s\n\nItem %s of the project's backlog.\n\n%s", title, number, item["body"])
	if in.More != "" {
		task += "\n\n## What the user said about it since\n\n" + in.More
	}
	started, err := u.startWorker.Execute(workers.StartWorkerInput{Project: in.Project, Item: in.Item, Title: title, Task: task, Model: in.Model, ByChat: in.ByChat, Touches: in.Touches})
	if started.Worker.ID == "" {
		return GivenItem{Refusal: started.Refusal}, err
	}
	// The worker is at it, whatever becomes of the mark.
	_, err = u.updateItem.Execute(items.UpdateItemInput{ID: in.Item, Changes: backlog.Item{"status": "doing"}})
	u.later(func() error {
		return u.buildItem.Execute(workers.RunWorkerInput{Project: in.Project, ID: started.Worker.ID})
	})
	return GivenItem{Worker: started.Worker.ID}, err
}
