package usecases

import (
	"context"
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ClearLaneUseCase gives back the disk that a project's workers take.
type ClearLaneUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
	rooms lanes.Rooms
}

// NewClearLaneUseCase returns the use case over rooms.
func NewClearLaneUseCase(kept lanes.Lanes, shift lanes.Shift, rooms lanes.Rooms) ClearLaneUseCase {
	return ClearLaneUseCase{kept, shift, rooms}
}

// Execute ends the workers of project and removes their sandboxes, and the copies made for the
// user. What the workers made can still be brought in.
func (u ClearLaneUseCase) Execute(ctx context.Context, project lanes.Project) error {
	u.shift.End(project, "")
	workers, err := u.lanes.Workers(project)
	if err != nil || len(workers) == 0 {
		return err // it never had a sandbox
	}
	for _, worker := range workers {
		if worker.Copy != "" {
			_, problem := u.lanes.Update(project, worker.ID, func(w *lanes.Worker) bool { w.Copy = ""; return true })
			err = errors.Join(err, problem)
		}
	}
	kept, problem := u.rooms.Kept(ctx)
	err = errors.Join(err, problem, u.lanes.Forget(project))
	for _, name := range project.Sandboxes(kept) {
		err = errors.Join(err, u.rooms.Remove(ctx, name))
	}
	return err
}
