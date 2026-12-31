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
	// Model is the one to use, which also says which agent does it, or "" for the usual ones.
	Model string
	// ByChat says that the project's chat wants it, which then hears of it.
	ByChat bool
	// Touches names the files and folders that it is to change, for an item that the chat has not on
	// its list yet.
	Touches []string
}

// StartWorkerResult is the worker, or why there is none.
type StartWorkerResult struct {
	Worker  lanes.Worker
	Refusal string
}

// StartWorkerUseCase asks for a worker. RunWorkerUseCase then has it do its work.
type StartWorkerUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	agents  lanes.Agents
	backlog lanes.Backlog
}

// NewStartWorkerUseCase returns the use case for workers that are one of agents, in the project that backlog is of.
func NewStartWorkerUseCase(kept lanes.Lanes, shift lanes.Shift, agents lanes.Agents, backlog lanes.Backlog) StartWorkerUseCase {
	return StartWorkerUseCase{kept, shift, agents, backlog}
}

// Execute refuses a project that cannot be built in a sandbox, and an item that a worker is at
// or whose work in the project the user did not check. The chat gets a worker for an item only when
// that is next on its list.
func (u StartWorkerUseCase) Execute(in StartWorkerInput) (StartWorkerResult, error) {
	lane, err := u.lanes.Lane(in.Project)
	if err != nil {
		return StartWorkerResult{}, err
	}
	if refusal := lane.Refusal(); refusal != "" {
		return StartWorkerResult{Refusal: refusal}, nil
	}
	agent, there := u.agents.With(in.Model)
	if !there {
		return StartWorkerResult{Refusal: "There is no model called " + lanes.Cut(in.Model, 40) + "."}, nil
	}
	if refusal, err := notAllowed(u.lanes, in.Project, agent); err != nil || refusal != "" {
		return StartWorkerResult{Refusal: refusal}, err
	}
	workers, err := u.lanes.Workers(in.Project)
	if err != nil {
		return StartWorkerResult{}, err
	}
	for _, worker := range workers {
		switch {
		case in.Item == "" || worker.Item != in.Item:
		case u.shift.On(in.Project, worker.ID), worker.Anothers(false, func() bool { return elsewhere(u.shift, in.Project) }):
			return StartWorkerResult{Refusal: "A worker is at this already."}, nil
		case in.ByChat && worker.State == lanes.Asking && worker.TakenOver(workers) == "":
			return StartWorkerResult{Refusal: "Worker " + worker.ID + " is at this and waits for an answer. Give it with tell_worker, or stop it first."}, nil
		case worker.BroughtUnchecked():
			// A new worker would hide what is left to check of the work that is in the project.
			return StartWorkerResult{Refusal: `What a worker made for this is in the project and waits for the user's check. They press "I checked it" once they did.`}, nil
		}
	}
	if in.ByChat && in.Item != "" {
		// Two that are started at once would not know of each other.
		defer u.shift.Hold(in.Project, theList)()
		if refusal, err := u.turn(in); err != nil || refusal != "" {
			return StartWorkerResult{Refusal: refusal}, err
		}
	}
	worker, err := u.lanes.Add(in.Project, lanes.Worker{
		Item: in.Item, Title: in.Title, Task: in.Task, Agent: agent.Name(), Model: in.Model, ByChat: in.ByChat, State: lanes.Working, Started: time.Now(),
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

// turn says why it is not the turn of the item, or "". One that is not on the list comes to its end,
// so one by itself is a list of one.
func (u StartWorkerUseCase) turn(in StartWorkerInput) (refusal string, err error) {
	list, places, err := placesOf(u.lanes, u.shift, u.backlog, in.Project)
	if err != nil {
		return "", err
	}
	if list.Has(in.Item) < 0 {
		items, err := u.backlog.Standings()
		if refusal = items[in.Item].Refusal(); err != nil || refusal != "" {
			return refusal, err
		}
		if _, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
			c.List.Add(lanes.Listed{Item: in.Item, Title: in.Title, Touches: in.Touches}, places)
		}); err != nil {
			return "", err
		}
		if list, places, err = placesOf(u.lanes, u.shift, u.backlog, in.Project); err != nil {
			return "", err
		}
	}
	if refusal = list.Refusal(places, in.Item); refusal != "" {
		return refusal, nil
	}
	// More would only wait, and the user could not change their order any more. Without one of the
	// list at work nobody would tell the chat when there is room.
	if u.shift.Full() && slices.ContainsFunc(places, func(p lanes.Place) bool { return p.State == lanes.AtWork }) {
		return "As many workers are at work as the user wants at once. Start it when one of them ended.", nil
	}
	return "", nil
}
