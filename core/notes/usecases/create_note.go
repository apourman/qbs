package usecases

import (
	"errors"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// CreateNoteInput is a new note. Folder is specs or research, and Area may be "".
type CreateNoteInput struct{ Folder, Area, Title string }

// NamedNote is where a note is, or why it is not there.
type NamedNote struct {
	Path    string
	Refusal notes.Refusal
}

// CreateNoteUseCase makes a note that has only its title.
type CreateNoteUseCase struct{ files notes.Files }

// NewCreateNoteUseCase returns the use case over files.
func NewCreateNoteUseCase(files notes.Files) CreateNoteUseCase { return CreateNoteUseCase{files} }

// Execute makes the note, and names its file after its title.
func (u CreateNoteUseCase) Execute(input CreateNoteInput) (NamedNote, error) {
	path, text, refusal := notes.New(input.Folder, input.Area, input.Title)
	if refusal != "" {
		return NamedNote{Refusal: refusal}, nil
	}
	err := u.files.Write(path, []byte(text), "")
	if errors.Is(err, notes.ErrChanged) {
		return NamedNote{Refusal: notes.Taken}, nil
	}
	return NamedNote{Path: path}, err
}
