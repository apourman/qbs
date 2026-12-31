package usecases

import (
	"context"
	"errors"
	"path/filepath"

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
// with no worker or chat in them. What workers had made in them is saved first. A sandbox whose
// work could not be saved is never removed. In a folder that another qbs serves, nothing happens
// to workers, and to a chat only when it is not answering.
func (u TidyLanesUseCase) Execute(ctx context.Context, folder string) error {
	u.shift.Serve(folder)
	u.shift.AwaitClosed(ctx, folder) // or what it has yet to save would be left until the next start
	beside := u.shift.Elsewhere(folder)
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
		if beside {
			err = errors.Join(err, u.closeIdleChat(ctx, project, kept))
			continue
		}
		gone := u.lanes.Gone(project)
		if !gone {
			err = errors.Join(err, u.recover(ctx, project, kept))
		}
		if u.shift.On(project, "") || u.calls.Now(project).Open {
			continue
		}
		workers, problem := u.lanes.Workers(project)
		held := lanes.Held(workers)
		for _, name := range project.Sandboxes(kept) {
			switch {
			case gone && problem == nil && held[name] == "": // nobody knows what is held otherwise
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

// closeIdleChat has a chat that another qbs keeps open, and that owes no answer, start anew
// where the user writes next. Two cannot use its sandbox at once, and the second would end the
// first one's in the middle of what the user says.
func (u TidyLanesUseCase) closeIdleChat(ctx context.Context, project lanes.Project, kept map[string]bool) error {
	chat, err := u.lanes.Chat(project)
	if err != nil || chat.Waits() || !kept[project.ChatSandbox()] || u.calls.Now(project).Open {
		return err
	}
	return u.booths.Close(ctx, project)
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
		// One that names a sandbox has work in it, however it ended.
		if worker.Sandbox == "" && (worker.State != lanes.Working || u.shift.On(project, worker.ID)) {
			continue
		}
		save := func(w *lanes.Worker) { w.Sandbox = "" }
		if _, there := kept[worker.Sandbox]; there {
			var closing error
			save, closing = u.save(ctx, project, worker)
			err = errors.Join(err, closing)
			kept[worker.Sandbox] = false
		}
		lost := false
		ended, problem := u.lanes.Update(project, worker.ID, func(w *lanes.Worker) bool {
			lost = w.State == lanes.Working
			save(w)
			if !lost {
				return true // it ended before, or the user left it since
			}
			if w.State == lanes.Asking {
				return true // it was done with its turn, and its question stands
			}
			if w.State = lanes.Working; !u.shift.On(project, w.ID) { // the user may just have had it carry on
				w.Lost()
			}
			return true
		})
		if err = errors.Join(err, problem); lost && (ended.CutOff() || ended.State == lanes.Asking) {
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

// save fetches what worker made from its sandbox, and returns what that changes about it. A
// worker keeps its sandbox when that fails. closing is why the sandbox could not be closed after.
func (u TidyLanesUseCase) save(ctx context.Context, project lanes.Project, worker lanes.Worker) (change func(*lanes.Worker), closing error) {
	report, made, changes, err, closing := rescue(ctx, u.lanes, u.code, u.rooms, project, worker)
	return func(w *lanes.Worker) {
		switch {
		case err != nil:
			w.Did(lanes.NotSaved(err))
		case w.State == lanes.Working:
			w.Finish(report, made, changes, false)
			w.Sandbox = ""
		default:
			w.Rescued(report, made, changes)
		}
	}, closing
}

// rescue takes what worker made out of the sandbox that holds it, and closes that. Its agent may
// still run in there.
func rescue(ctx context.Context, kept lanes.Lanes, code lanes.Code, rooms lanes.Rooms, project lanes.Project, worker lanes.Worker) (report lanes.Report, made string, changes []lanes.Change, err, closing error) {
	ctx, cancel := context.WithTimeout(ctx, saving)
	defer cancel()
	if err = rooms.Again(ctx, worker.Sandbox); err == nil {
		report, made, changes, err = take(ctx, kept, code, rooms, RunWorkerInput{Project: project, ID: worker.ID}, worker.Sandbox, worker.From.Commit)
	}
	// Also after a failure, since this is what looks through the notes.
	return report, made, changes, err, rooms.Close(context.WithoutCancel(ctx), worker.Sandbox)
}
