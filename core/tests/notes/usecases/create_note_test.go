package usecases_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestMakingANoteSparesOtherNotes(t *testing.T) {
	f := &files{notes: map[string]string{at: "one", "research/b.md": "other"}}
	create := app.NewCreateNoteUseCase(f)
	if made, err := create.Execute(app.CreateNoteInput{Folder: "research", Title: "B"}); err != nil || made.Refusal != notes.Taken {
		t.Errorf("%+v %v", made, err)
	}
	if made, err := create.Execute(app.CreateNoteInput{Folder: "specs", Title: "Sign in"}); err != nil || f.notes[made.Path] != "# Sign in\n\n" {
		t.Errorf("%+v %v", made, err)
	}
}
