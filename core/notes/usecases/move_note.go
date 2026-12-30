package usecases

import (
	"errors"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// MoveNoteInput is the loose note at Path, which is to go to the project. Folder is specs
// or research.
type MoveNoteInput struct{ Path, Folder string }

// MoveNoteUseCase gives a loose note to a project.
type MoveNoteUseCase struct{ loose, project notes.Files }

// NewMoveNoteUseCase returns the use case that moves notes of loose to project.
func NewMoveNoteUseCase(loose, project notes.Files) MoveNoteUseCase {
	return MoveNoteUseCase{loose, project}
}

// Execute moves the note, as its file is, and never over another one. It copies it and
// then deletes it, since the project's notes may be on another disk.
func (u MoveNoteUseCase) Execute(input MoveNoteInput) (NamedNote, error) {
	if !strings.HasPrefix(input.Path, notes.Loose+"/") {
		return NamedNote{Refusal: notes.Missing}, nil
	}
	content, now, err := open(u.loose, input.Path)
	if err != nil || now.Refusal != "" {
		return NamedNote{Refusal: now.Refusal}, err
	}
	to, refusal := notes.Filed(input.Path, input.Folder)
	if refusal != "" {
		return NamedNote{Refusal: refusal}, nil
	}
	err = u.project.Write(to, content, "")
	if errors.Is(err, notes.ErrChanged) {
		return NamedNote{Refusal: notes.Taken}, nil
	}
	if err != nil {
		return NamedNote{}, err
	}
	if err = u.loose.Delete(input.Path, now.Version); err == nil {
		return NamedNote{Path: to}, nil
	}
	// The note stays where it was, so the copy goes.
	if undone := u.project.Delete(to, now.Version); undone != nil {
		return NamedNote{}, errors.Join(err, undone)
	}
	if errors.Is(err, notes.ErrChanged) {
		return NamedNote{Refusal: notes.Changed}, nil
	}
	return NamedNote{}, err
}
