package usecases

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// TidyLanesUseCase looks after what an earlier qbs left: its sandboxes, and the workers and chats
// that it was ended under.
type TidyLanesUseCase struct {
	lanes  lanes.Lanes
	shift  lanes.Shift
	calls  lanes.Calls
	code   lanes.Code
	rooms  lanes.Rooms
	booths lanes.Booths
}

// NewTidyLanesUseCase returns the use case over rooms.
func NewTidyLanesUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls, code lanes.Code, rooms lanes.Rooms, booths lanes.Booths) TidyLanesUseCase {
	return TidyLanesUseCase{kept, shift, calls, code, rooms, booths}
}

// Execute removes those of projects in folder that are gone, and stops the others that run
// with no worker or chat in them. What workers had made in them is saved first. Another qbs may
// look after other folders.
func (u TidyLanesUseCase) Execute(ctx context.Context, folder string) error {
	projects, err := u.lanes.Projects()
	if err != nil || len(projects) == 0 {
		return err
	}
	kept, err := u.rooms.Kept(ctx)
	if err != nil {
		return err
	}
	for _, project := range projects {
		if filepath.Dir(project.Code) != filepath.Clean(folder) {
			continue
		}
		gone := u.lanes.Gone(project)
		if !gone {
			err = errors.Join(err, u.recover(ctx, project, kept))
		}
		if u.shift.On(project, "") || u.calls.Now(project).Open {
			continue
		}
		for _, name := range project.Sandboxes(kept) {
			switch {
			case gone:
				err = errors.Join(err, u.rooms.Remove(ctx, name))
			case kept[name] && name == project.ChatSandbox():
				err = errors.Join(err, u.booths.Close(ctx, project))
			case kept[name]:
				err = errors.Join(err, u.rooms.Close(ctx, name))
			}
		}
	}
	return err
}

// recover ends the workers that an earlier qbs did not, and the chat's answer. Nobody of this qbs
// has a sandbox yet, though the user may have had a worker carry on already.
func (u TidyLanesUseCase) recover(ctx context.Context, project lanes.Project, kept map[string]bool) error {
	workers, err := u.lanes.Workers(project)
	if err != nil {
		return err
	}
	asks := false
	for _, worker := range workers {
		if worker.State != lanes.Working || worker.Sandbox == "" && u.shift.On(project, worker.ID) {
			continue
		}
		save := func(*lanes.Worker) {}
		if _, there := kept[worker.Sandbox]; there {
			var closing error
			save, closing = u.save(ctx, project, worker)
			err = errors.Join(err, closing)
			kept[worker.Sandbox] = false
		}
		ended, problem := u.lanes.Update(project, worker.ID, func(w *lanes.Worker) bool {
			save(w)
			w.Sandbox = ""
			if w.State == lanes.Asking {
				return true // it was done with its turn, and its question stands
			}
			if w.State = lanes.Working; !u.shift.On(project, w.ID) { // the user may just have had it carry on
				w.Lost()
			}
			return true
		})
		if err = errors.Join(err, problem); ended.CutOff() || ended.State == lanes.Asking {
			_, problem = u.lanes.UpdateChat(project, func(c *lanes.Chat) { c.WorkerEnded(ended) })
			err = errors.Join(err, problem)
			asks = asks || ended.State == lanes.Asking
		}
	}
	chat, problem := u.lanes.Chat(project)
	if problem == nil && len(chat.Entries) > 0 && !u.calls.Now(project).Open {
		_, problem = u.lanes.UpdateChat(project, (*lanes.Chat).Lost)
	}
	if asks && problem == nil {
		problem = wake(u.lanes, u.calls, project) // or the question would reach nobody
	}
	return errors.Join(err, problem)
}

// save fetches what worker made from its sandbox, and returns what that changes about it. closing
// is why the sandbox could not be closed after it.
func (u TidyLanesUseCase) save(ctx context.Context, project lanes.Project, worker lanes.Worker) (change func(*lanes.Worker), closing error) {
	ctx, cancel := context.WithTimeout(ctx, saving)
	defer cancel()
	var report lanes.Report
	var made string
	var changes []lanes.Change
	// Its agent may still run in there.
	err := u.rooms.Again(ctx, worker.Sandbox)
	if err == nil {
		report, made, changes, err = take(ctx, u.lanes, u.code, u.rooms, RunWorkerInput{Project: project, ID: worker.ID}, worker.Sandbox, worker.From.Commit)
	}
	// Also after a failure, since this is what looks through the notes.
	closing = u.rooms.Close(context.WithoutCancel(ctx), worker.Sandbox)
	return func(w *lanes.Worker) {
		if err != nil {
			w.Did(lanes.Step{At: time.Now(), Text: "What it made last could not be saved: " + err.Error()})
			return
		}
		w.Finish(report, made, changes, false)
	}, closing
}
