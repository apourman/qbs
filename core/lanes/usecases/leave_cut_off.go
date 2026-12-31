package usecases

import (
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// LeaveCutOffUseCase leaves what was interrupted in a lane as it is, as if the user had stopped it.
type LeaveCutOffUseCase struct{ lanes lanes.Lanes }

// NewLeaveCutOffUseCase returns the use case over kept.
func NewLeaveCutOffUseCase(kept lanes.Lanes) LeaveCutOffUseCase { return LeaveCutOffUseCase{kept} }

// Execute keeps what the workers made. Each can still carry on by itself. The list stops, since nobody
// would go on with it.
func (u LeaveCutOffUseCase) Execute(project lanes.Project) error {
	kept := u.lanes
	workers, err := kept.Workers(project)
	for _, worker := range workers {
		if worker.CutOff() {
			_, problem := kept.Update(project, worker.ID, func(w *lanes.Worker) bool { w.Leave(); return true })
			err = errors.Join(err, problem)
		}
	}
	chat, problem := kept.Chat(project)
	if problem == nil && chat.Trouble.Help == lanes.CarryOn {
		_, problem = kept.UpdateChat(project, (*lanes.Chat).Halt)
	}
	return errors.Join(err, problem, stopList(kept, project))
}
