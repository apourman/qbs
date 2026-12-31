package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// ShowAtWorkUseCase says who is at work, whose work would be interrupted if qbs ended now.
type ShowAtWorkUseCase struct {
	shift lanes.Shift
	calls lanes.Calls
}

// NewShowAtWorkUseCase returns the use case over shift and calls.
func NewShowAtWorkUseCase(shift lanes.Shift, calls lanes.Calls) ShowAtWorkUseCase {
	return ShowAtWorkUseCase{shift, calls}
}

// Execute counts those of this qbs.
func (u ShowAtWorkUseCase) Execute() lanes.WorkNow {
	return lanes.WorkNow{Workers: u.shift.AtWork(), Chats: u.calls.Busy()}
}
