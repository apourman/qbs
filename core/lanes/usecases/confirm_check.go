package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// ConfirmCheckInput names the worker whose list of what is left the user went through.
type ConfirmCheckInput struct {
	Project lanes.Project
	ID      string
}

// ConfirmCheckUseCase takes the user's word that they checked what a worker could not. Only
// their own click may run it, never an agent.
type ConfirmCheckUseCase struct{ lanes lanes.Lanes }

// NewConfirmCheckUseCase returns the use case over kept.
func NewConfirmCheckUseCase(kept lanes.Lanes) ConfirmCheckUseCase { return ConfirmCheckUseCase{kept} }

// Execute returns an event when nothing of the item is left then.
func (u ConfirmCheckUseCase) Execute(in ConfirmCheckInput) (*lanes.WorkDone, error) {
	worker, err := u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
		waits := w.WaitsForCheck()
		w.Checked = w.Checked || waits
		return waits
	})
	if err != nil {
		return nil, err
	}
	return done(worker), nil
}
