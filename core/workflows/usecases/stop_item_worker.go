package usecases

import (
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// StopWorker ends workers.
type StopWorker interface {
	Execute(in workers.StopWorkerInput) (*lanes.WorkerEnded, error)
}

// StopItemWorkerUseCase ends a worker as the user or the chat says, with what that means for its item.
type StopItemWorkerUseCase struct {
	stopWorker StopWorker
	listItems  ListItems
	updateItem UpdateItem
}

// NewStopItemWorkerUseCase returns the use case for the backlog that listItems reads.
func NewStopItemWorkerUseCase(stopWorker StopWorker, listItems ListItems, updateItem UpdateItem) StopItemWorkerUseCase {
	return StopItemWorkerUseCase{stopWorker, listItems, updateItem}
}

// Execute has the item of one that waited for an answer and had made nothing be open again. One
// that was at work sees to that itself when it ends.
func (u StopItemWorkerUseCase) Execute(in workers.StopWorkerInput) error {
	ended, err := u.stopWorker.Execute(in)
	if err != nil || ended == nil {
		return err
	}
	return openAgain(u.listItems, u.updateItem, ended.Item)
}
