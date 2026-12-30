// Package usecases gives a project's backlog items to workers, and brings in what they made.
package usecases

import (
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// StartWorkerInput is what a worker is asked.
type StartWorkerInput struct {
	Project lanes.Project
	// Item is the id of the backlog item it builds.
	Item, Title string
	// Task is all it is told about it.
	Task string
}

// StartWorkerResult is the worker, or why there is none.
type StartWorkerResult struct {
	Worker  lanes.Worker
	Refusal string
}

// StartWorkerUseCase asks for a worker. RunWorkerUseCase then has it do its work.
type StartWorkerUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
	agent lanes.Agent
}

// NewStartWorkerUseCase returns the use case for workers that are agent.
func NewStartWorkerUseCase(kept lanes.Lanes, shift lanes.Shift, agent lanes.Agent) StartWorkerUseCase {
	return StartWorkerUseCase{kept, shift, agent}
}

// Execute refuses a project that cannot be built in a sandbox, and an item that a worker is at
// or whose work in the project the user did not check.
func (u StartWorkerUseCase) Execute(in StartWorkerInput) (StartWorkerResult, error) {
	lane, err := u.lanes.Lane(in.Project)
	if err != nil {
		return StartWorkerResult{}, err
	}
	if refusal := lane.Refusal(); refusal != "" {
		return StartWorkerResult{Refusal: refusal}, nil
	}
	workers, err := u.lanes.Workers(in.Project)
	if err != nil {
		return StartWorkerResult{}, err
	}
	for _, worker := range workers {
		switch {
		case worker.Item != in.Item:
		case u.shift.On(in.Project, worker.ID):
			return StartWorkerResult{Refusal: "A worker is at this already."}, nil
		case worker.Brought.Commit != "" && worker.WaitsForCheck():
			// A new worker would hide what is left to check of the work that is in the project.
			return StartWorkerResult{Refusal: `What a worker made for this is in the project and waits for your check. Press "I checked it" once you did.`}, nil
		}
	}
	worker, err := u.lanes.Add(in.Project, lanes.Worker{
		Item: in.Item, Title: in.Title, Task: in.Task, Agent: u.agent.Name(), State: lanes.Working, Started: time.Now(),
	})
	if err != nil {
		return StartWorkerResult{}, err
	}
	u.shift.Begin(in.Project, worker.ID)
	return StartWorkerResult{Worker: worker}, nil
}
