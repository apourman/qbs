package usecases

import (
	"fmt"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ChooseAtOnceUseCase sets how many workers work at a time, of all projects together.
type ChooseAtOnceUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
}

// NewChooseAtOnceUseCase returns the use case over kept.
func NewChooseAtOnceUseCase(kept lanes.Lanes, shift lanes.Shift) ChooseAtOnceUseCase {
	return ChooseAtOnceUseCase{kept, shift}
}

// Execute has more begin at once. With fewer, those at work go on, and the next ones wait.
func (u ChooseAtOnceUseCase) Execute(n int) (refusal string, err error) {
	if n < 1 || n > lanes.MostAtOnce {
		return fmt.Sprintf("Choose between 1 and %d workers.", lanes.MostAtOnce), nil
	}
	if err := u.lanes.SaveAtOnce(n); err != nil {
		return "", err
	}
	u.shift.Look()
	return "", nil
}
