package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// AnnounceClosingUseCase tells a qbs that starts meanwhile that this one is about to close, so
// that it looks after what this one leaves only once that is saved.
type AnnounceClosingUseCase struct{ shift lanes.Shift }

// NewAnnounceClosingUseCase returns the use case over shift.
func NewAnnounceClosingUseCase(shift lanes.Shift) AnnounceClosingUseCase {
	return AnnounceClosingUseCase{shift}
}

// Execute returns at once. Closing ends when the workers have.
func (u AnnounceClosingUseCase) Execute() { u.shift.Closing() }
