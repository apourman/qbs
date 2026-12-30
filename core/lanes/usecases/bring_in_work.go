package usecases

import (
	"context"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// BringInWorkInput names a worker that has ended.
type BringInWorkInput struct {
	Project lanes.Project
	ID      string
}

// BroughtInWork is what came of it.
type BroughtInWork struct {
	Merged lanes.Merged
	// Done is there when nothing of the item is left.
	Done *lanes.WorkDone
}

// BringInWorkUseCase puts what a worker made in the project.
type BringInWorkUseCase struct {
	lanes lanes.Lanes
	code  lanes.Code
}

// NewBringInWorkUseCase returns the use case over code.
func NewBringInWorkUseCase(kept lanes.Lanes, code lanes.Code) BringInWorkUseCase {
	return BringInWorkUseCase{kept, code}
}

// Execute makes it one step in the project's history on this computer, and sends nothing
// anywhere. Unless all of it fits, the project stays as it is.
func (u BringInWorkUseCase) Execute(ctx context.Context, in BringInWorkInput) (BroughtInWork, error) {
	worker, err := u.lanes.Update(in.Project, in.ID, func(*lanes.Worker) bool { return false })
	if err != nil {
		return BroughtInWork{}, err
	}
	if refusal := worker.Refusal(); refusal != "" {
		return BroughtInWork{Merged: lanes.Merged{Refusal: refusal}}, nil
	}
	merged, err := u.code.BringIn(ctx, in.Project, worker)
	if err != nil || merged.Brought.Commit == "" {
		return BroughtInWork{Merged: merged}, err
	}
	worker, err = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { w.Brought = merged.Brought; return true })
	return BroughtInWork{Merged: merged, Done: done(worker)}, err
}

func done(worker lanes.Worker) *lanes.WorkDone {
	if !worker.Done() {
		return nil
	}
	return &lanes.WorkDone{Item: worker.Item}
}
