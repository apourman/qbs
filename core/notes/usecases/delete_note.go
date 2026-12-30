package usecases

import (
	"errors"
	"io/fs"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// DeleteNoteInput names a note and the version of it that the person saw.
type DeleteNoteInput struct{ Path, Version string }

// DeleteNoteUseCase deletes a note, unless somebody changed it since the person saw it.
type DeleteNoteUseCase struct{ files notes.Files }

// NewDeleteNoteUseCase returns the use case over files.
func NewDeleteNoteUseCase(files notes.Files) DeleteNoteUseCase { return DeleteNoteUseCase{files} }

// Execute deletes the note, or says why not.
func (u DeleteNoteUseCase) Execute(input DeleteNoteInput) (notes.Refusal, error) {
	if !notes.Writable(input.Path) {
		return notes.Missing, nil
	}
	err := u.files.Delete(input.Path, input.Version)
	switch {
	case errors.Is(err, notes.ErrChanged):
		return notes.Changed, nil
	case errors.Is(err, fs.ErrNotExist):
		return notes.Missing, nil
	case errors.Is(err, notes.ErrLinked):
		return notes.Linked, nil
	}
	return "", err
}
