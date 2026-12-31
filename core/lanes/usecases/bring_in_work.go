package usecases

import (
	"cmp"
	"context"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// BringInWorkInput names a worker that has ended.
type BringInWorkInput struct {
	Project lanes.Project
	ID      string
	// ByChat says that it is the project's chat that wants it, and not the user.
	ByChat bool
}

// BroughtInWork is what came of it.
type BroughtInWork struct {
	Merged lanes.Merged
	// Worker is whose work it is, once it is in the project.
	Worker lanes.Worker
	// Left is what the user has to check before the work is done.
	Left []string
	// Done is there when nothing of an item is left.
	Done *lanes.WorkDone
}

// BringInWorkUseCase puts what a worker made in the project.
type BringInWorkUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	code    lanes.Code
	servers lanes.Servers
}

// NewBringInWorkUseCase returns the use case over code.
func NewBringInWorkUseCase(kept lanes.Lanes, shift lanes.Shift, code lanes.Code, servers lanes.Servers) BringInWorkUseCase {
	return BringInWorkUseCase{kept, shift, code, servers}
}

// Execute makes it one step in the project's history on this computer, and sends nothing
// anywhere. Unless all of it fits, the project stays as it is.
func (u BringInWorkUseCase) Execute(ctx context.Context, in BringInWorkInput) (BroughtInWork, error) {
	// The user and the chat may both want it now, or the chat may tell the worker more.
	defer u.shift.Hold(in.Project, in.ID)()
	worker, err := u.lanes.Worker(in.Project, in.ID)
	if err != nil {
		return BroughtInWork{}, err
	}
	workers, err := u.lanes.Workers(in.Project)
	if err != nil {
		return BroughtInWork{}, err
	}
	refusal := worker.Refusal()
	if in.ByChat {
		chat, err := u.lanes.Chat(in.Project)
		if err != nil {
			return BroughtInWork{}, err
		}
		refusal = cmp.Or(worker.ChatRefusal(), chat.List.BringInRefusal(worker.Item))
	}
	if refusal = cmp.Or(refusal, worker.TakenOver(workers)); refusal != "" {
		return BroughtInWork{Merged: lanes.Merged{Refusal: refusal}}, nil
	}
	merged, err := u.code.BringIn(ctx, in.Project, worker)
	if err != nil || merged.Brought.Commit == "" {
		return BroughtInWork{Merged: merged}, err
	}
	u.servers.Changed(in.Project) // what is served shows it
	worker, err = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
		w.Brought, w.ByChat = merged.Brought, w.ByChat || in.ByChat
		return true
	})
	if err != nil {
		return BroughtInWork{Merged: merged}, err
	}
	brought := BroughtInWork{Merged: merged, Worker: worker, Done: done(worker)}
	if worker.WaitsForCheck() {
		brought.Left = worker.Report.Left
	}
	if worker.ByChat {
		_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
			c.Note("Brought into the project: " + worker.Title)
			if brought.Left != nil {
				c.Left(worker)
			}
			if !in.ByChat {
				c.Tell("The user brought in the work of worker " + worker.ID + ".")
			}
		})
	}
	return brought, err
}

func done(worker lanes.Worker) *lanes.WorkDone {
	if !worker.Done() || worker.Item == "" {
		return nil
	}
	return &lanes.WorkDone{Item: worker.Item}
}
