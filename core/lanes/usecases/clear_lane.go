package usecases

import (
	"context"
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ClearLaneUseCase gives back the disk that a project's workers and its chat take.
type ClearLaneUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	calls   lanes.Calls
	rooms   lanes.Rooms
	servers lanes.Servers
	stages  lanes.Stages
}

// NewClearLaneUseCase returns the use case over rooms.
func NewClearLaneUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls, rooms lanes.Rooms, servers lanes.Servers, stages lanes.Stages) ClearLaneUseCase {
	return ClearLaneUseCase{kept, shift, calls, rooms, servers, stages}
}

// Execute ends the workers of project, closes its chat and stops serving it, and removes their
// sandboxes, the copies made for the user and what Docker kept. What the workers made can still be brought in, but
// they do not carry on. What could not be saved from a sandbox goes with it, as the user says. The chat goes on with the next message.
// It refuses while another qbs may be at a worker, whose work would go too.
func (u ClearLaneUseCase) Execute(ctx context.Context, project lanes.Project) error {
	before, err := u.lanes.Workers(project)
	if err != nil {
		return err
	}
	for _, w := range before {
		if w.Anothers(u.shift.On(project, w.ID), func() bool { return elsewhere(u.shift, project) }) {
			return lanes.Trouble{Text: "Another qbs may be at a worker here, so nothing was cleared. Do it there, or stop that qbs."}
		}
	}
	u.calls.End(project) // first, so that it starts no other worker
	u.shift.End(project, "")
	u.servers.End(project)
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
	kept, unlisted := u.rooms.Kept(ctx)
	err = errors.Join(err, unlisted, u.lanes.Forget(project))
	for _, name := range project.Sandboxes(kept) {
		problem := u.rooms.Remove(ctx, name)
		err = errors.Join(err, problem)
		if problem == nil {
			delete(kept, name)
		}
	}
	// No worker's sandbox is held for it any more. It is read again, since workers ended meanwhile.
	after, unread := u.lanes.Workers(project)
	err = errors.Join(err, unread)
	for _, worker := range after {
		// Without the list of them nothing is known to be gone.
		if _, there := kept[worker.Sandbox]; unlisted == nil && worker.Sandbox != "" && !there {
			_, problem := u.lanes.Update(project, worker.ID, func(w *lanes.Worker) bool { w.Sandbox = ""; return true })
			err = errors.Join(err, problem)
		}
	}
	return errors.Join(err, u.rooms.Forget(project), u.stages.Discard(project))
}
