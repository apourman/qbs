package usecases_test

import (
	"io/fs"
	"strings"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// files are notes in memory. Before each change another program does meanwhile, if set.
type files struct {
	notes     map[string]string
	meanwhile func()
}

func (f *files) Read(path string) ([]byte, error) {
	if text, ok := f.notes[path]; ok {
		return []byte(text), nil
	}
	return nil, fs.ErrNotExist
}

func (f *files) as(path, version string) bool {
	if f.meanwhile != nil {
		f.meanwhile()
	}
	text, ok := f.notes[path]
	return !ok && version == "" || ok && notes.Version([]byte(text)) == version
}

func (f *files) Write(path string, content []byte, version string) error {
	if !f.as(path, version) {
		return notes.ErrChanged
	}
	f.notes[path] = string(content)
	return nil
}

func (f *files) Move(from, to string) error {
	if _, ok := f.notes[to]; ok {
		return fs.ErrExist
	}
	if _, ok := f.notes[from]; !ok {
		return fs.ErrNotExist
	}
	f.notes[to] = f.notes[from]
	delete(f.notes, from)
	return nil
}

func (f *files) Delete(path, version string) error {
	if !f.as(path, version) {
		return notes.ErrChanged
	}
	delete(f.notes, path)
	return nil
}

const at = "research/a.md"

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

func TestMakingRenamingAndDeletingSpareOtherNotes(t *testing.T) {
	f := &files{notes: map[string]string{at: "one", "research/b.md": "other"}}
	create, rename, remove := app.NewCreateNoteUseCase(f), app.NewRenameNoteUseCase(f), app.NewDeleteNoteUseCase(f)
	if made, err := create.Execute(app.CreateNoteInput{Folder: "research", Title: "B"}); err != nil || made.Refusal != notes.Taken {
		t.Errorf("%+v %v", made, err)
	}
	if made, err := create.Execute(app.CreateNoteInput{Folder: "specs", Title: "Sign in"}); err != nil || f.notes[made.Path] != "# Sign in\n\n" {
		t.Errorf("%+v %v", made, err)
	}
	if named, err := rename.Execute(app.RenameNoteInput{Path: at, Name: "b"}); err != nil || named.Refusal != notes.Taken {
		t.Errorf("%+v %v", named, err)
	}
	if named, err := rename.Execute(app.RenameNoteInput{Path: at, Name: "x/c"}); err != nil || f.notes[named.Path] != "one" || f.notes[at] != "" {
		t.Errorf("%+v %v", named, err)
	}
	if refusal, err := remove.Execute(app.DeleteNoteInput{Path: "research/b.md", Version: "seen before"}); err != nil || refusal != notes.Changed || f.notes["research/b.md"] != "other" {
		t.Errorf("%q %v", refusal, err)
	}
	if refusal, err := remove.Execute(app.DeleteNoteInput{Path: "research/b.md", Version: notes.Version([]byte("other"))}); err != nil || refusal != "" || f.notes["research/b.md"] != "" {
		t.Errorf("%q %v", refusal, err)
	}
}
