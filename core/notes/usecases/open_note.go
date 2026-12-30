package usecases

import (
	"errors"
	"io/fs"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// OpenedNote is a note as a person changes it, or why it cannot be.
type OpenedNote struct {
	// Text is all of it, with its title and its frontmatter.
	Text string
	// Version is what SaveNoteInput and DeleteNoteInput name it by.
	Version string
	Refusal notes.Refusal
}

// OpenNoteUseCase opens a note for a person to change.
type OpenNoteUseCase struct{ files notes.Files }

// NewOpenNoteUseCase returns the use case over files.
func NewOpenNoteUseCase(files notes.Files) OpenNoteUseCase { return OpenNoteUseCase{files} }

// Execute opens the note at path.
func (u OpenNoteUseCase) Execute(path string) (OpenedNote, error) {
	_, opened, err := open(u.files, path)
	return opened, err
}

// open reads the note at path, also as it is in its file.
func open(files notes.Files, path string) ([]byte, OpenedNote, error) {
	if !notes.Writable(path) {
		return nil, OpenedNote{Refusal: notes.Missing}, nil
	}
	content, err := files.Read(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, OpenedNote{Refusal: notes.Missing}, nil
	case errors.Is(err, notes.ErrLinked):
		return nil, OpenedNote{Refusal: notes.Linked}, nil
	case err != nil:
		return nil, OpenedNote{}, err
	}
	text, ok := notes.Shown(content)
	if !ok {
		return nil, OpenedNote{Refusal: notes.NotText}, nil
	}
	return content, OpenedNote{Text: text, Version: notes.Version(content)}, nil
}
