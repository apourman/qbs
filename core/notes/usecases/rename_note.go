package usecases

import (
	"errors"
	"io/fs"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// RenameNoteInput is a new name for the note at Path. Name is what comes after its note
// folder, so it can also move the note to another area: auth/sign-in.
type RenameNoteInput struct{ Path, Name string }

// RenameNoteUseCase gives a note another name. Links to it stay as they are.
type RenameNoteUseCase struct{ files notes.Files }

// NewRenameNoteUseCase returns the use case over files.
func NewRenameNoteUseCase(files notes.Files) RenameNoteUseCase { return RenameNoteUseCase{files} }

// Execute renames the note, and never over another one.
func (u RenameNoteUseCase) Execute(input RenameNoteInput) (NamedNote, error) {
	if !notes.Writable(input.Path) {
		return NamedNote{Refusal: notes.Missing}, nil
	}
	to, refusal := notes.Renamed(input.Path, input.Name)
	if refusal != "" || to == input.Path {
		return NamedNote{Path: to, Refusal: refusal}, nil
	}
	err := u.files.Move(input.Path, to)
	switch {
	case errors.Is(err, fs.ErrExist):
		return NamedNote{Refusal: notes.Taken}, nil
	case errors.Is(err, fs.ErrNotExist):
		return NamedNote{Refusal: notes.Missing}, nil
	case errors.Is(err, notes.ErrLinked):
		return NamedNote{Refusal: notes.Linked}, nil
	case errors.Is(err, notes.ErrInProject):
		return NamedNote{Refusal: notes.InProject}, nil
	}
	return NamedNote{Path: to}, err
}
