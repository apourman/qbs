package usecases

import (
	"errors"
	"slices"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// ListLostNotesInput names the projects that are there.
type ListLostNotesInput struct {
	// Shown have notes, or the user took them off the list.
	Shown []string
	// Empty have a home for their notes with none in it.
	Empty []string
}

// ListLostNotesUseCase names the projects whose notes are all gone, and could come back.
type ListLostNotesUseCase struct{ histories notes.Histories }

// NewListLostNotesUseCase returns the use case over histories.
func NewListLostNotesUseCase(histories notes.Histories) ListLostNotesUseCase {
	return ListLostNotesUseCase{histories}
}

// Execute returns their names. An empty one may never have had a note, though versions are kept
// of other files there, such as the list of what Claude remembers.
func (u ListLostNotesUseCase) Execute(in ListLostNotesInput) ([]string, error) {
	kept, err := u.histories.Kept()
	lost := slices.DeleteFunc(kept, func(name string) bool {
		if !slices.Contains(in.Empty, name) {
			return slices.Contains(in.Shown, name)
		}
		gone, failed := u.histories.Deleted(name)
		err = errors.Join(err, failed)
		return !gone
	})
	return lost, err
}
