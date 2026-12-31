package usecases

import (
	"context"
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ClearLaneUseCase gives back the disk that a project's workers and its chat take.
type ClearLaneUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
	calls lanes.Calls
	rooms lanes.Rooms
}

// NewClearLaneUseCase returns the use case over rooms.
func NewClearLaneUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls, rooms lanes.Rooms) ClearLaneUseCase {
	return ClearLaneUseCase{kept, shift, calls, rooms}
}

// Execute ends the workers of project and closes its chat, and removes their sandboxes and the
// copies made for the user. What the workers made can still be brought in, but
// they do not carry on. The chat goes on with the next message.
func (u ClearLaneUseCase) Execute(ctx context.Context, project lanes.Project) error {
	u.calls.End(project) // first, so that it starts no other worker
	u.shift.End(project, "")
	workers, err := u.lanes.Workers(project)
	if err != nil {
		return err
	}
	if chat, err := u.lanes.Chat(project); err != nil || len(workers) == 0 && len(chat.Entries) == 0 {
		return err // it never had a sandbox
	}
	for _, worker := range workers {
		if worker.Copy != "" || worker.State == lanes.Asking {
			_, problem := u.lanes.Update(project, worker.ID, func(w *lanes.Worker) bool {
				w.Copy = ""
				if w.State == lanes.Asking {
					w.Leave() // its conversation goes, so no answer can reach it
				}
				return true
			})
			err = errors.Join(err, problem)
		}
	}
	u.calls.End(project) // which a worker that ended may have woken
	kept, problem := u.rooms.Kept(ctx)
	err = errors.Join(err, problem, u.lanes.Forget(project))
	for _, name := range project.Sandboxes(kept) {
		err = errors.Join(err, u.rooms.Remove(ctx, name))
	}
	return errors.Join(err, u.rooms.Forget(project))
}
