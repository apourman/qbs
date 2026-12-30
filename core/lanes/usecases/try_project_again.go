package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// TryProjectAgainUseCase overrules what workers said that a sandbox cannot do for a project.
type TryProjectAgainUseCase struct{ lanes lanes.Lanes }

// NewTryProjectAgainUseCase returns the use case over kept.
func NewTryProjectAgainUseCase(kept lanes.Lanes) TryProjectAgainUseCase {
	return TryProjectAgainUseCase{kept}
}

// Execute forgets it, so the project gets workers and the next one finds out anew.
func (u TryProjectAgainUseCase) Execute(project lanes.Project) error {
	return u.lanes.SaveLane(project, lanes.Lane{})
}
