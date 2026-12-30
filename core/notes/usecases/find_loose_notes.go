package usecases

import (
	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// FindLooseNotesUseCase says which notes belong to no project.
type FindLooseNotesUseCase struct{ shelf notes.Shelf }

// NewFindLooseNotesUseCase returns the use case over shelf.
func NewFindLooseNotesUseCase(shelf notes.Shelf) FindLooseNotesUseCase {
	return FindLooseNotesUseCase{shelf}
}

// Execute finds them.
func (u FindLooseNotesUseCase) Execute() (shared.LooseNotes, error) { return u.shelf.Loose() }
