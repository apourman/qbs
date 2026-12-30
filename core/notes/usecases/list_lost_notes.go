package usecases

import notes "github.com/apourman/qbs/core/notes/domain"

// ListLostNotesUseCase names the projects whose notes are all gone, and could come back.
type ListLostNotesUseCase struct{ histories notes.Histories }

// NewListLostNotesUseCase returns the use case over histories.
func NewListLostNotesUseCase(histories notes.Histories) ListLostNotesUseCase {
	return ListLostNotesUseCase{histories}
}

// Execute returns their names.
func (u ListLostNotesUseCase) Execute() ([]string, error) { return u.histories.Lost() }
