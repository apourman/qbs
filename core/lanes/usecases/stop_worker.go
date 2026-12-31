package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// StopWorkerInput names one worker of a project, or all of them without an ID, or all there are
// without a project.
type StopWorkerInput struct {
	Project lanes.Project
	ID      string
	// Closing says that they end because qbs does, all there are, and go on when the user says so.
	Closing bool
}

// StopWorkerUseCase ends workers.
type StopWorkerUseCase struct{ shift lanes.Shift }

// NewStopWorkerUseCase returns the use case over shift.
func NewStopWorkerUseCase(shift lanes.Shift) StopWorkerUseCase { return StopWorkerUseCase{shift} }

// Execute returns when nothing of them runs any more. What they made is saved.
func (u StopWorkerUseCase) Execute(in StopWorkerInput) {
	if in.Closing {
		u.shift.Close()
		return
	}
	u.shift.End(in.Project, in.ID)
}
