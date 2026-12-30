package usecases_test

import (
	"strings"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestSavingNeverOverwritesWhatSomebodyElseWrote(t *testing.T) {
	f := &files{notes: map[string]string{at: "one"}}
	save := app.NewSaveNoteUseCase(f)
	opened, err := app.NewOpenNoteUseCase(f).Execute(at)
	if err != nil || opened.Text != "one" {
		t.Fatalf("%+v %v", opened, err)
	}
	saved, err := save.Execute(app.SaveNoteInput{Path: at, Text: "two", Version: opened.Version})
	if err != nil || saved.Refusal != "" || f.notes[at] != "two" {
		t.Fatalf("%+v %v: %q", saved, err, f.notes[at])
	}

	refused := func(when, version string) {
		t.Helper()
		got, err := save.Execute(app.SaveNoteInput{Path: at, Text: "mine", Version: version})
		if err != nil || got.Refusal != notes.Changed || got.Now.Text != "theirs" || f.notes[at] != "theirs" {
			t.Errorf("%s: %+v %v, %q in the file", when, got, err, f.notes[at])
		}
	}
	f.notes[at] = "theirs"
	refused("changed before", saved.Version)
	refused("new, but there", "")
	f.notes[at] = "two"
	f.meanwhile = func() { f.notes[at] = "theirs" }
	refused("changed while it was saved", saved.Version)
	f.meanwhile = nil

	// Whoever saw both may choose theirs to be replaced.
	now, _ := app.NewOpenNoteUseCase(f).Execute(at)
	if got, _ := save.Execute(app.SaveNoteInput{Path: at, Text: "mine", Version: now.Version}); got.Refusal != "" || f.notes[at] != "mine" {
		t.Errorf("%+v: %q", got, f.notes[at])
	}
}

func TestSavingANoteThatWasDeletedTakesAChoice(t *testing.T) {
	f := &files{notes: map[string]string{}}
	save := app.NewSaveNoteUseCase(f)
	if got, _ := save.Execute(app.SaveNoteInput{Path: at, Text: "mine", Version: "x"}); got.Refusal != notes.Missing || len(f.notes) > 0 {
		t.Errorf("%+v %v", got, f.notes)
	}
	if got, _ := save.Execute(app.SaveNoteInput{Path: at, Text: "mine"}); got.Refusal != "" || f.notes[at] != "mine" {
		t.Errorf("%+v %v", got, f.notes)
	}
	if got, _ := save.Execute(app.SaveNoteInput{Path: "backlog/items/001.md", Text: "mine"}); got.Refusal != notes.Missing || len(f.notes) != 1 {
		t.Errorf("%+v %v", got, f.notes)
	}
	if got, _ := save.Execute(app.SaveNoteInput{Path: "research/big.md", Text: strings.Repeat("x", shared.MaxFile+1)}); got.Refusal != notes.TooBig || len(f.notes) != 1 {
		t.Errorf("%+v, a note qbs could not read again", got.Refusal)
	}
}
