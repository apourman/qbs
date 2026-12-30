// Package usecases gives a project's backlog items to workers, and brings in what they made.
package usecases

import (
	"slices"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// StartWorkerInput is what a worker is asked.
type StartWorkerInput struct {
	Project lanes.Project
	// Item is the id of the backlog item it builds, or "".
	Item, Title string
	// Task is all it is told about it.
	Task string
	// Model is the one to use, or "" for the agent's usual one.
	Model string
	// ByChat says that the project's chat wants it, which then hears of it.
	ByChat bool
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
	if in.Model != "" && !slices.ContainsFunc(u.agent.Models(), func(model lanes.Model) bool { return model.Name == in.Model }) {
		return StartWorkerResult{Refusal: u.agent.Name() + " has no model called " + lanes.Cut(in.Model, 40) + "."}, nil
	}
	workers, err := u.lanes.Workers(in.Project)
	if err != nil {
		return StartWorkerResult{}, err
	}
	for _, worker := range workers {
		switch {
		case in.Item == "" || worker.Item != in.Item:
		case u.shift.On(in.Project, worker.ID):
			return StartWorkerResult{Refusal: "A worker is at this already."}, nil
		case worker.BroughtUnchecked():
			// A new worker would hide what is left to check of the work that is in the project.
			return StartWorkerResult{Refusal: `What a worker made for this is in the project and waits for the user's check. They press "I checked it" once they did.`}, nil
		}
	}
	worker, err := u.lanes.Add(in.Project, lanes.Worker{
		Item: in.Item, Title: in.Title, Task: in.Task, Agent: u.agent.Name(), Model: in.Model, ByChat: in.ByChat, State: lanes.Working, Started: time.Now(),
	})
	if err != nil {
		return StartWorkerResult{}, err
	}
	u.shift.Begin(in.Project, worker.ID)
	if in.ByChat {
		_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { c.Note("Started a worker: " + worker.Title) })
	}
	return StartWorkerResult{Worker: worker}, err
}
