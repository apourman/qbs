package usecases_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestRenamingANoteSparesOtherNotes(t *testing.T) {
	f := &files{notes: map[string]string{at: "one", "research/b.md": "other"}}
	rename := app.NewRenameNoteUseCase(f)
	if named, err := rename.Execute(app.RenameNoteInput{Path: at, Name: "b"}); err != nil || named.Refusal != notes.Taken {
		t.Errorf("%+v %v", named, err)
	}
	if named, err := rename.Execute(app.RenameNoteInput{Path: at, Name: "x/c"}); err != nil || f.notes[named.Path] != "one" || f.notes[at] != "" {
		t.Errorf("%+v %v", named, err)
	}
}

func TestANoteIsNotRenamedIntoAProjectsFolder(t *testing.T) {
	const path = notes.Loose + "/idea.md"
	f := &files{notes: map[string]string{path: "one"}, taken: notes.Loose + "/app/"}
	renameNote := app.NewRenameNoteUseCase(f)
	if named, err := renameNote.Execute(app.RenameNoteInput{Path: path, Name: "app/research/idea"}); err != nil || named.Refusal != notes.InProject || f.notes[path] != "one" {
		t.Errorf("%+v %v", named, err)
	}
}
