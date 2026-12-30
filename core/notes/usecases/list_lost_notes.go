package usecases

import (
	"slices"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// ListLostNotesUseCase names the projects whose notes are all gone, and could come back.
type ListLostNotesUseCase struct{ histories notes.Histories }

// NewListLostNotesUseCase returns the use case over histories.
func NewListLostNotesUseCase(histories notes.Histories) ListLostNotesUseCase {
	return ListLostNotesUseCase{histories}
}

// Execute returns their names. Those at shown have notes, or the user took them off the list.
func (u ListLostNotesUseCase) Execute(shown []string) ([]string, error) {
	kept, err := u.histories.Kept()
	return slices.DeleteFunc(kept, func(name string) bool { return slices.Contains(shown, name) }), err
}
