package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// ShowAtOnceUseCase says how many workers work at a time, of all projects together.
type ShowAtOnceUseCase struct{ lanes lanes.Lanes }

// NewShowAtOnceUseCase returns the use case over kept.
func NewShowAtOnceUseCase(kept lanes.Lanes) ShowAtOnceUseCase { return ShowAtOnceUseCase{kept} }

// Execute reads what the user chose.
func (u ShowAtOnceUseCase) Execute() (int, error) { return u.lanes.AtOnce() }
