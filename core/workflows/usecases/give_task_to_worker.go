package usecases

import (
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// GiveTaskToWorkerUseCase gives a worker something that is in no backlog.
type GiveTaskToWorkerUseCase struct {
	startWorker StartWorker
	buildItem   BuildItem
	// later runs what goes on after Execute returned.
	later func(run func() error)
}

// NewGiveTaskToWorkerUseCase returns the use case.
func NewGiveTaskToWorkerUseCase(startWorker StartWorker, buildItem BuildItem, later func(run func() error)) GiveTaskToWorkerUseCase {
	return GiveTaskToWorkerUseCase{startWorker, buildItem, later}
}

// Execute starts the worker and leaves it to its work.
func (u GiveTaskToWorkerUseCase) Execute(in workers.StartWorkerInput) (GivenItem, error) {
	started, err := u.startWorker.Execute(in)
	if started.Worker.ID == "" {
		return GivenItem{Refusal: started.Refusal}, err
	}
	u.later(func() error {
		return u.buildItem.Execute(workers.RunWorkerInput{Project: in.Project, ID: started.Worker.ID})
	})
	return GivenItem{Worker: started.Worker.ID}, err
}
