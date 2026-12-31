package usecases

import (
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// LeaveCutOffUseCase leaves what was interrupted in a lane as it is, as if the user had stopped it.
type LeaveCutOffUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
}

// NewLeaveCutOffUseCase returns the use case over kept.
func NewLeaveCutOffUseCase(kept lanes.Lanes, shift lanes.Shift) LeaveCutOffUseCase {
	return LeaveCutOffUseCase{kept, shift}
}

// Execute keeps what the workers made, also what a killed qbs has yet to save. Each can still
// carry on by itself. The events are of those that had made nothing for their items.
func (u LeaveCutOffUseCase) Execute(project lanes.Project) ([]lanes.WorkerEnded, error) {
	workers, err := present(u.lanes, u.shift, project)
	latest := map[string]bool{}
	for _, worker := range lanes.Latest(workers) {
		latest[worker.ID] = true // one that was taken over is not over with its item
	}
	var ended []lanes.WorkerEnded
	for _, worker := range workers {
		if !worker.CutOff() {
			continue
		}
		release := u.shift.Hold(project, worker.ID) // it may be told to carry on just now
		left := false
		worker, problem := u.lanes.Update(project, worker.ID, func(w *lanes.Worker) bool {
			if w.State == lanes.Working && !u.shift.On(project, w.ID) && !elsewhere(u.shift, project) {
				w.Lost() // as the page shows it, before anything wrote that
			}
			if left = w.CutOff(); left {
				w.Leave()
			}
			return left
		})
		release()
		err = errors.Join(err, problem)
		if left && problem == nil && latest[worker.ID] && worker.Made == "" && worker.Item != "" {
			ended = append(ended, lanes.WorkerEnded{Item: worker.Item})
		}
	}
	chat, problem := u.lanes.Chat(project)
	if problem == nil && chat.Trouble.Help == lanes.CarryOn {
		_, problem = u.lanes.UpdateChat(project, (*lanes.Chat).Halt)
	}
	return ended, errors.Join(err, problem)
}
