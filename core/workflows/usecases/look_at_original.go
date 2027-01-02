package usecases

import (
	notes "github.com/apourman/qbs/core/notes/usecases"
	making "github.com/apourman/qbs/core/projects/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// The use cases LookAtOriginalUseCase runs.
type (
	// LookAtCode says what there is of a project to bring in, without its notes.
	LookAtCode interface {
		Execute(making.LookAtOriginalInput) (making.LookedAt, error)
	}
	// LookAtNotesThere says what notes it has.
	LookAtNotesThere interface {
		Execute(shared.Place) (notes.NotesThere, error)
	}
)

// LookedAtOriginal is a project to bring in.
type LookedAtOriginal struct {
	making.LookedAt
	Notes notes.NotesThere
}

// LookAtOriginalUseCase says what bringing in a project copies and what stays behind.
type LookAtOriginalUseCase struct {
	lookAtCode       LookAtCode
	lookAtNotesThere LookAtNotesThere
}

// NewLookAtOriginalUseCase returns the use case over the use cases it runs.
func NewLookAtOriginalUseCase(code LookAtCode, notes LookAtNotesThere) LookAtOriginalUseCase {
	return LookAtOriginalUseCase{code, notes}
}

// Execute only reads.
func (u LookAtOriginalUseCase) Execute(in making.LookAtOriginalInput) (LookedAtOriginal, error) {
	code, err := u.lookAtCode.Execute(in)
	looked := LookedAtOriginal{LookedAt: code}
	// Without a name there is no project to look for notes of.
	if err != nil || code.Name == "" || code.Source.Address != "" {
		return looked, err
	}
	if looked.Notes, err = u.lookAtNotesThere.Execute(code.Source.Place); looked.Refusal == "" {
		looked.Refusal = looked.Notes.Refusal
	}
	return looked, err
}
