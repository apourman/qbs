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
type StopWorkerUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
}

// NewStopWorkerUseCase returns the use case over shift.
func NewStopWorkerUseCase(kept lanes.Lanes, shift lanes.Shift) StopWorkerUseCase {
	return StopWorkerUseCase{kept, shift}
}

// Execute returns when nothing of them runs any more. What they made is saved. One that is named
// and waits for an answer is stopped too, so that nothing waits for it. Its question stays when
// many are ended, or when qbs closes.
func (u StopWorkerUseCase) Execute(in StopWorkerInput) error {
	if in.Closing {
		u.shift.Close()
		return nil
	}
	u.shift.End(in.Project, in.ID)
	if in.ID == "" {
		return nil
	}
	left := false
	worker, err := u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
		if left = w.State == lanes.Asking; left {
			w.Leave()
		}
		return left
	})
	if err != nil || !left {
		return err
	}
	_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { c.WorkerEnded(worker) })
	return err
}
