package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// ShowWorkerInput names a worker.
type ShowWorkerInput struct {
	Project lanes.Project
	ID      string
}

// ShowWorkerUseCase shows one worker, whatever it was asked for.
type ShowWorkerUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
}

// NewShowWorkerUseCase returns the use case over kept.
func NewShowWorkerUseCase(kept lanes.Lanes, shift lanes.Shift) ShowWorkerUseCase {
	return ShowWorkerUseCase{kept, shift}
}

// Execute fails with an error matching fs.ErrNotExist when there is none.
func (u ShowWorkerUseCase) Execute(in ShowWorkerInput) (ShownItem, error) {
	lane, err := u.lanes.Lane(in.Project)
	if err != nil {
		return ShownItem{}, err
	}
	worker, err := u.lanes.Worker(in.Project, in.ID)
	if err == nil && worker.State == lanes.Working && !u.shift.On(in.Project, in.ID) {
		// It may have ended by itself since.
		if worker, err = u.lanes.Worker(in.Project, in.ID); worker.State == lanes.Working {
			worker.Lost()
		}
	}
	return ShownItem{Worker: worker, Lane: lane}, err
}
