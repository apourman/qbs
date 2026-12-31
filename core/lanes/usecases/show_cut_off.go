package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// CutOff is what of a lane was interrupted, by the end of qbs or the limit of the user's plan, and
// goes on when the user says so.
type CutOff struct {
	// Workers has their ids.
	Workers []string
	Chat    bool
}

// ShowCutOffUseCase says what of a lane was interrupted.
type ShowCutOffUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
}

// NewShowCutOffUseCase returns the use case over kept.
func NewShowCutOffUseCase(kept lanes.Lanes, shift lanes.Shift) ShowCutOffUseCase {
	return ShowCutOffUseCase{kept, shift}
}

// Execute reads the lane.
func (u ShowCutOffUseCase) Execute(project lanes.Project) (CutOff, error) {
	workers, err := present(u.lanes, u.shift, project)
	if err != nil {
		return CutOff{}, err
	}
	var cut CutOff
	for _, worker := range lanes.Latest(workers) {
		if worker.CutOff() {
			cut.Workers = append(cut.Workers, worker.ID)
		}
	}
	chat, err := u.lanes.Chat(project)
	cut.Chat = chat.Trouble.Help == lanes.CarryOn
	return cut, err
}
