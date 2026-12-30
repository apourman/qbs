package usecases

import (
	"bytes"
	"errors"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// SaveNoteInput is the text for the note at Path.
type SaveNoteInput struct {
	Path, Text string
	// Version is that of the OpenedNote the text was made from, or "" for a note that is
	// not there, such as one deleted meanwhile.
	Version string
}

// SavedNote has the version of the note as it was saved, or why it was not.
type SavedNote struct {
	Version string
	Refusal notes.Refusal
	// Now is the note as it is, when Refusal is notes.Changed.
	Now OpenedNote
}

// SaveNoteUseCase saves what a person wrote, unless somebody else changed the note since.
type SaveNoteUseCase struct{ files notes.Files }

// NewSaveNoteUseCase returns the use case over files.
func NewSaveNoteUseCase(files notes.Files) SaveNoteUseCase { return SaveNoteUseCase{files} }

// Execute saves input.
func (u SaveNoteUseCase) Execute(input SaveNoteInput) (SavedNote, error) {
	was, now, err := open(u.files, input.Path)
	gone := now.Refusal == notes.Missing && input.Version == "" && notes.Writable(input.Path)
	switch {
	case err != nil:
		return SavedNote{}, err
	case now.Refusal != "" && !gone:
		return SavedNote{Refusal: now.Refusal}, nil
	case now.Version != input.Version:
		return SavedNote{Refusal: notes.Changed, Now: now}, nil
	}
	if gone && !notes.Nameable(input.Path) {
		return SavedNote{Refusal: notes.BadName}, nil
	}
	content := notes.Written(was, input.Text)
	switch {
	case len(content) > shared.MaxFile:
		return SavedNote{Refusal: notes.TooBig}, nil
	case !gone && bytes.Equal(content, was):
		return SavedNote{Version: now.Version}, nil
	}
	err = u.files.Write(input.Path, content, input.Version)
	if !errors.Is(err, notes.ErrChanged) {
		return SavedNote{Version: notes.Version(content)}, err
	}
	// Somebody was quicker by a moment.
	_, now, err = open(u.files, input.Path)
	if now.Refusal != "" {
		return SavedNote{Refusal: now.Refusal}, err
	}
	return SavedNote{Refusal: notes.Changed, Now: now}, err
}
