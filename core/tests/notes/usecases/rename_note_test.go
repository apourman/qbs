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
