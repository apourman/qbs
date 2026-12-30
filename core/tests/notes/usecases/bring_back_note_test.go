package usecases_test

import (
	"errors"
	"io/fs"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

// past keeps what the notes of files are when it is asked to.
type past struct {
	notes.History
	files *files
	texts map[string]string
	fails error
}

func (p *past) Keep(path string) (string, error) {
	text, ok := p.files.notes[path]
	if !ok || p.fails != nil {
		return "", p.fails
	}
	id := notes.PastID([]byte(text))
	p.texts[id] = text
	return id, nil
}

func (p *past) Read(id string) ([]byte, error) {
	if text, ok := p.texts[id]; ok {
		return []byte(text), nil
	}
	return nil, fs.ErrNotExist
}

func (p *past) Of(string) ([]notes.Past, error) { return []notes.Past{{ID: "one"}}, nil }

func TestBringingANoteBackCanBeTakenBack(t *testing.T) {
	f := &files{notes: map[string]string{at: "one"}}
	history := &past{files: f, texts: map[string]string{}}
	bringBack := app.NewBringBackNoteUseCase(f, history)
	one, _ := history.Keep(at)
	f.notes[at] = "spoiled" // nobody kept this yet
	brought, err := bringBack.Execute(app.BringBackNoteInput{Path: at, Version: one})
	if err != nil || brought.Refusal != "" || f.notes[at] != "one" {
		t.Fatalf("%+v %v %q", brought, err, f.notes)
	}
	if again, err := bringBack.Execute(app.BringBackNoteInput{Path: at, Version: brought.Was}); err != nil || again.Was != one || f.notes[at] != "spoiled" {
		t.Errorf("%+v %v %q", again, err, f.notes)
	}
	delete(f.notes, at)
	brought, err = bringBack.Execute(app.BringBackNoteInput{Path: at, Version: one})
	if err != nil || brought != (app.BroughtBack{}) || f.notes[at] != "one" {
		t.Errorf("%+v %v %q", brought, err, f.notes)
	}
	if _, err = bringBack.Execute(app.BringBackNoteInput{Path: at, Version: brought.Was}); err != nil || len(f.notes) > 0 {
		t.Errorf("%v %q", err, f.notes)
	}
}

func TestANoteIsNotReplacedWhenThatCouldNotBeTakenBack(t *testing.T) {
	f := &files{notes: map[string]string{at: "now"}}
	history := &past{files: f, texts: map[string]string{"old": "one"}}
	bringBack := app.NewBringBackNoteUseCase(f, history)
	refused := func(version string, want notes.Refusal) {
		t.Helper()
		if brought, err := bringBack.Execute(app.BringBackNoteInput{Path: at, Version: version}); err != nil || brought.Refusal != want || f.notes[at] == "one" {
			t.Errorf("%+v %v %q", brought, err, f.notes)
		}
	}
	refused("unknown", notes.NoSuchPast)
	f.meanwhile = func() { f.notes[at] = "written meanwhile" }
	refused("old", notes.ChangedNow)
	f.meanwhile = nil
	history.fails = notes.ErrTooBig
	refused("old", notes.NotKeptNow)
	history.fails = errors.New("no git")
	if _, err := bringBack.Execute(app.BringBackNoteInput{Path: at, Version: "old"}); err != history.fails || f.notes[at] == "one" {
		t.Errorf("%v %q", err, f.notes)
	}
}

func TestANoteThatIsTooBigStillShowsWhatItWas(t *testing.T) {
	list := app.NewListVersionsUseCase(&past{files: &files{}, fails: notes.ErrTooBig})
	if versions, err := list.Execute(at); err != nil || versions.Refusal != notes.TooBigToKeep || len(versions.List) != 1 {
		t.Errorf("%+v %v", versions, err)
	}
}
