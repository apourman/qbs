package usecases

import (
	"errors"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// KeepVersionsUseCase takes in what changed in the notes of every project.
type KeepVersionsUseCase struct{ histories notes.Histories }

// NewKeepVersionsUseCase returns the use case over histories.
func NewKeepVersionsUseCase(histories notes.Histories) KeepVersionsUseCase {
	return KeepVersionsUseCase{histories}
}

// Execute goes on with the next project when one fails, and begins no other once leaving
// says so.
func (u KeepVersionsUseCase) Execute(leaving func() bool) error {
	all, err := u.histories.All()
	errs := []error{err}
	for _, history := range all {
		if leaving() {
			break
		}
		_, err := history.KeepAll()
		errs = append(errs, err, history.Tidy())
	}
	return errors.Join(errs...)
}
