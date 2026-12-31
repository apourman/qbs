package usecases

import (
	"cmp"
	"strings"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// TellWorkerInput is a message for a worker.
type TellWorkerInput struct {
	Project     lanes.Project
	ID, Message string
	// CarryOn is in place of a message: the user has the worker go on with what it was at.
	CarryOn bool
}

// ToldWorker is what came of it.
type ToldWorker struct {
	Worker lanes.Worker
	// Again says that the worker had ended and carries on, which RunWorkerUseCase has it do.
	Again   bool
	Refusal string
}

// TellWorkerUseCase gives a worker a message from the project's chat: a change of mind while it
// works, or what is not right yet once it ended.
type TellWorkerUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	backlog lanes.Backlog
}

// NewTellWorkerUseCase returns the use case over kept, for the project that backlog is of.
func NewTellWorkerUseCase(kept lanes.Lanes, shift lanes.Shift, backlog lanes.Backlog) TellWorkerUseCase {
	return TellWorkerUseCase{kept, shift, backlog}
}

// Execute leaves the message where a worker that is just ending finds it too.
func (u TellWorkerUseCase) Execute(in TellWorkerInput) (ToldWorker, error) {
	lane, err := u.lanes.Lane(in.Project)
	if err != nil {
		return ToldWorker{}, err
	}
	// What the chat names may be no worker, and must hold nothing else then.
	if _, err := u.lanes.Worker(in.Project, in.ID); err != nil {
		return ToldWorker{}, err
	}
	defer u.shift.Hold(in.Project, in.ID)()
	workers, err := u.lanes.Workers(in.Project)
	if err != nil {
		return ToldWorker{}, err
	}
	refusal := ""
	if !in.CarryOn {
		defer u.shift.Hold(in.Project, theList)()
		list, places, err := placesOf(u.lanes, u.shift, u.backlog, in.Project)
		if err != nil {
			return ToldWorker{}, err
		}
		for _, w := range workers {
			if w.ID == in.ID {
				refusal = list.TellRefusal(places, w)
			}
		}
	}
	var told ToldWorker
	question := "" // that this message answers
	told.Worker, err = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
		if w.State == lanes.Asking {
			question = strings.Join(strings.Fields(w.Report.Question), " ")
		}
		on := w.State == lanes.Working && u.shift.On(in.Project, w.ID)
		another := ""
		if w.Anothers(on, func() bool { return elsewhere(u.shift, in.Project) }) {
			another = "Another qbs may be at this worker. Tell it there, or stop that qbs."
		}
		if told.Refusal = cmp.Or(another, lane.Refusal(), w.TakenOver(workers), refusal); on || told.Refusal == "" {
			if in.CarryOn {
				told.Again, told.Refusal = true, w.CarryOn(on)
			} else {
				told.Again, told.Refusal = w.Tell(in.Message, on)
			}
		}
		return told.Refusal == ""
	})
	if err != nil {
		return ToldWorker{}, err // it was not told
	}
	if told.Refusal != "" {
		return told, nil
	}
	if told.Again {
		u.shift.Begin(in.Project, in.ID)
	} else {
		u.shift.Ring(in.Project, in.ID)
	}
	_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
		if in.CarryOn {
			c.WorkerCarriesOn(told.Worker)
			return
		}
		if question != "" {
			// The user sees what was answered in their name, whatever the chat says.
			c.Note("Answered the worker on “" + lanes.Cut(told.Worker.Title, 60) + "”, which asked “" + lanes.Cut(question, 150) + "”: " + in.Message)
			return
		}
		c.Note("Told the worker on “" + told.Worker.Title + "”: " + in.Message)
	})
	return told, err
}
