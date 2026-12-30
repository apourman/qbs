package usecases_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestDeletingANoteTakesTheVersionThatWasSeen(t *testing.T) {
	f := &files{notes: map[string]string{at: "one", "research/b.md": "other"}}
	remove := app.NewDeleteNoteUseCase(f)
	if refusal, err := remove.Execute(app.DeleteNoteInput{Path: "research/b.md", Version: "seen before"}); err != nil || refusal != notes.Changed || f.notes["research/b.md"] != "other" {
		t.Errorf("%q %v", refusal, err)
	}
	if refusal, err := remove.Execute(app.DeleteNoteInput{Path: "research/b.md", Version: notes.Version([]byte("other"))}); err != nil || refusal != "" || f.notes["research/b.md"] != "" {
		t.Errorf("%q %v", refusal, err)
	}
}
