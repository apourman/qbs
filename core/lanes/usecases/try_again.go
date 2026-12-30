package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// TryAgainUseCase overrules what workers said that a sandbox cannot do for a project.
type TryAgainUseCase struct{ lanes lanes.Lanes }

// NewTryAgainUseCase returns the use case over kept.
func NewTryAgainUseCase(kept lanes.Lanes) TryAgainUseCase { return TryAgainUseCase{kept} }

// Execute forgets it, so the project gets workers and the next one finds out anew.
func (u TryAgainUseCase) Execute(project lanes.Project) error {
	return u.lanes.SaveLane(project, lanes.Lane{})
}
