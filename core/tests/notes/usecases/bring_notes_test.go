package usecases_test

import (
	"strings"
	"testing"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// elsewhere stands in for a system that a project is on, with its notes beside the code.
type elsewhere struct {
	notes.There
	holds  notes.Holding
	worked time.Time
}

func (elsewhere) Real(path string) string                   { return path }
func (elsewhere) Name(string) string                        { return "box" }
func (elsewhere) ClaudeMemory(string) string                { return "/memory" }
func (elsewhere) Memories(string) notes.Kept                { return notes.Kept{Dir: "/memory"} }
func (elsewhere) HasNotes(path, _ string) bool              { return strings.HasSuffix(path, ".specs") }
func (elsewhere) IsRepository(string) bool                  { return true }
func (elsewhere) Parent(string) string                      { return "/old/box" }
func (elsewhere) Homes(string) ([]notes.Home, error)        { return nil, nil }
func (elsewhere) Last(string) []notes.Home                  { return nil }
func (e elsewhere) Holds(notes.Part) (notes.Holding, error) { return e.holds, nil }
func (e elsewhere) Worked(string) time.Time                 { return e.worked }

// arriving stands in for the notes folder here.
type arriving struct {
	notes.BroughtNotes
	there   bool
	copied  []string
	settled bool
}

func (a *arriving) Home(name, _ string) (string, bool, error) { return "/vault/" + name, a.there, nil }
func (a *arriving) Begin(string) (string, error)              { return "/building", nil }
func (a *arriving) Copy(_ shared.Place, part notes.Part, _ string, _ notes.Links, _ func(int)) (int, []string, error) {
	a.copied = append(a.copied, part.Kind)
	return 1, nil, nil
}
func (a *arriving) Settle(string, string, string, string) error { a.settled = true; return nil }
func (a *arriving) Unpoint(string) error                        { return nil }

func TestNotesAreBroughtOnce(t *testing.T) {
	open := func(shared.Place) notes.There { return elsewhere{} }
	in := app.BringNotesInput{Name: "box", From: shared.Place{Folder: "/old/box"}, Project: "/repos/box", Report: func(int) {}}
	here := &arriving{}
	done, err := app.NewBringNotesUseCase(open, here).Execute(in)
	if err != nil || done.Home != "/vault/box" || done.Files != len(here.copied) || done.Files == 0 || !here.settled {
		t.Errorf("%+v, %v", done, err)
	}
	here = &arriving{there: true}
	if _, err := app.NewBringNotesUseCase(open, here).Execute(in); err != nil || len(here.copied) > 0 || here.settled {
		t.Errorf("done again, it changed something: %+v, %v", here, err)
	}
}

func TestWhatIsSaidAboutTheNotesThere(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	system := elsewhere{holds: notes.Holding{Files: 1, Closed: []string{"specs/a"}}, worked: now.Add(-time.Minute)}
	looked, err := app.NewLookAtNotesThereUseCase(func(shared.Place) notes.There { return system }, func() time.Time { return now }).Execute(shared.Place{Folder: "/old/box"})
	if err != nil || !looked.Working || !strings.Contains(looked.Refusal, "may not read") {
		t.Errorf("%+v, %v", looked, err)
	}
}
