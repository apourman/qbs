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
	// had are the IDs that the note at each path had.
	had   map[string][]string
	fails error
}

func pastOf(f *files) *past {
	return &past{files: f, texts: map[string]string{}, had: map[string][]string{}}
}

func (p *past) Keep(path string) (string, error) {
	if p.fails != nil {
		return "", p.fails
	}
	text, ok := p.files.notes[path]
	if !ok {
		if len(p.had[path]) > 0 {
			p.had[path] = append(p.had[path], "")
		}
		return "", nil
	}
	id := notes.PastID([]byte(text))
	p.texts[id], p.had[path] = text, append(p.had[path], id)
	return id, nil
}

func (p *past) Read(id string) ([]byte, error) {
	if text, ok := p.texts[id]; ok {
		return []byte(text), nil
	}
	return nil, fs.ErrNotExist
}

func (p *past) Of(path string) ([]notes.Past, error) {
	var list []notes.Past
	for _, id := range p.had[path] {
		list = append(list, notes.Past{ID: id})
	}
	return list, nil
}

func TestBringingANoteBackCanBeTakenBack(t *testing.T) {
	f := &files{notes: map[string]string{at: "one"}}
	history := pastOf(f)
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
	history := pastOf(f)
	history.texts["old"], history.had[at] = "one", []string{"old"}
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

// A version goes only to where a note had it, whatever else a request names.
func TestAVersionComesBackOnlyWhereItWas(t *testing.T) {
	const picture = "artifacts/shop/shape.png"
	f := &files{notes: map[string]string{at: "one", picture: "\xff"}}
	history := pastOf(f)
	bringBack := app.NewBringBackNoteUseCase(f, history)
	one, _ := history.Keep(at)
	shape, _ := history.Keep(picture)
	delete(f.notes, picture)
	for _, input := range []app.BringBackNoteInput{{Path: "backlog/items/999-new.md", Version: one}, {Path: "artifacts/new.sh", Version: one}, {Path: picture, Version: one}, {Path: at, Version: shape}} {
		if brought, err := bringBack.Execute(input); err != nil || brought.Refusal != notes.NoSuchPast || len(f.notes) != 1 || f.notes[at] != "one" {
			t.Errorf("%+v: %+v %v %q", input, brought, err, f.notes)
		}
	}
	if brought, err := bringBack.Execute(app.BringBackNoteInput{Path: picture, Version: shape}); err != nil || brought.Refusal != "" || f.notes[picture] != "\xff" {
		t.Errorf("%+v %v %q", brought, err, f.notes)
	}
}
