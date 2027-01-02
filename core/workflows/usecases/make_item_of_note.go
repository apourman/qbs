package usecases

import (
	"strings"
	"time"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	notes "github.com/apourman/qbs/core/notes/domain"
	changes "github.com/apourman/qbs/core/notes/usecases"
	overview "github.com/apourman/qbs/core/overview/domain"
)

// The use cases MakeItemOfNoteUseCase runs, beside CreateItem.
type (
	// OpenNote opens the note.
	OpenNote interface {
		Execute(path string) (changes.OpenedNote, error)
	}
	// DeleteNote deletes it once its item is there.
	DeleteNote interface {
		Execute(changes.DeleteNoteInput) (notes.Refusal, error)
	}
)

// MakeItemOfNoteInput is the loose note at Path, which begins with notes.Loose.
type MakeItemOfNoteInput struct{ Path string }

// MadeItem is the backlog item made of a note, or why there is none.
type MadeItem struct {
	ID      string
	Refusal string
	// Kept says that the note is still there, since it could not be deleted.
	Kept bool
}

// MakeItemOfNoteUseCase makes a loose note into an item of a project's backlog.
type MakeItemOfNoteUseCase struct {
	openNote   OpenNote
	createItem CreateItem
	deleteNote DeleteNote
}

// NewMakeItemOfNoteUseCase returns the use case over the loose notes' openNote and
// deleteNote and the project's createItem.
func NewMakeItemOfNoteUseCase(openNote OpenNote, createItem CreateItem, deleteNote DeleteNote) MakeItemOfNoteUseCase {
	return MakeItemOfNoteUseCase{openNote, createItem, deleteNote}
}

// Execute adds the item and then deletes the note, so that a failure loses nothing.
func (u MakeItemOfNoteUseCase) Execute(input MakeItemOfNoteInput) (MadeItem, error) {
	rest, loose := strings.CutPrefix(input.Path, notes.Loose+"/")
	if !loose {
		return MadeItem{Refusal: string(notes.Missing)}, nil
	}
	opened, err := u.openNote.Execute(input.Path)
	if err != nil || opened.Refusal != "" {
		return MadeItem{Refusal: string(opened.Refusal)}, err
	}
	note := overview.NewNote(overview.Loose, rest, time.Time{}, opened.Text)
	created, err := u.createItem.Execute(backlog.Item{"title": backlog.QuotedTitle(note.Title), "kind": "idea", "source": "a note of your own", "body": note.Text})
	if err != nil || created.Refusal != "" {
		return MadeItem{Refusal: string(created.Refusal)}, err
	}
	// Making it again would add a second item, so what goes wrong now is only told.
	refusal, err := u.deleteNote.Execute(changes.DeleteNoteInput{Path: input.Path, Version: opened.Version})
	return MadeItem{ID: created.Item["id"], Kept: refusal != "" || err != nil}, nil
}
