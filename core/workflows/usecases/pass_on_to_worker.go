package usecases

import (
	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// TellWorker gives a worker a message.
type TellWorker interface {
	Execute(in workers.TellWorkerInput) (workers.ToldWorker, error)
}

// PassOnToWorkerUseCase passes a message on to a worker, and has one that ended carry on.
type PassOnToWorkerUseCase struct {
	tellWorker TellWorker
	listItems  ListItems
	updateItem UpdateItem
	buildItem  BuildItem
	// later runs what goes on after Execute returned.
	later func(run func() error)
}

// NewPassOnToWorkerUseCase returns the use case for the backlog that listItems reads.
func NewPassOnToWorkerUseCase(tellWorker TellWorker, listItems ListItems, updateItem UpdateItem, buildItem BuildItem, later func(run func() error)) PassOnToWorkerUseCase {
	return PassOnToWorkerUseCase{tellWorker, listItems, updateItem, buildItem, later}
}

// Execute marks the item of a worker that carries on as being worked on, unless it is over with.
func (u PassOnToWorkerUseCase) Execute(in workers.TellWorkerInput) (workers.ToldWorker, error) {
	told, err := u.tellWorker.Execute(in)
	if !told.Again || told.Refusal != "" {
		return told, err
	}
	if id := told.Worker.Item; id != "" {
		list, _ := u.listItems.Execute() // the worker is at it, whatever becomes of the mark
		for _, item := range list {
			if item["id"] == id && !item.Closed() && !item.BeingBuilt() {
				_, err = u.updateItem.Execute(items.UpdateItemInput{ID: id, Changes: backlog.Item{"status": "doing"}})
			}
		}
	}
	u.later(func() error {
		return u.buildItem.Execute(workers.RunWorkerInput{Project: in.Project, ID: in.ID})
	})
	return told, err
}
