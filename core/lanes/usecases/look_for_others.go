package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// LookForOthersUseCase says whether another qbs runs the workers of a folder's projects too.
type LookForOthersUseCase struct{ shift lanes.Shift }

// NewLookForOthersUseCase returns the use case over shift.
func NewLookForOthersUseCase(shift lanes.Shift) LookForOthersUseCase {
	return LookForOthersUseCase{shift}
}

// Execute also says that this one serves folder, again if it made way for a successor that did
// not start.
func (u LookForOthersUseCase) Execute(folder string) bool {
	u.shift.Serve(folder)
	return u.shift.Elsewhere(folder)
}
