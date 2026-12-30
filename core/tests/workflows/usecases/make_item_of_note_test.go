package usecases_test

import (
	"errors"
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	tracking "github.com/apourman/qbs/core/backlog/usecases"
	notes "github.com/apourman/qbs/core/notes/domain"
	changes "github.com/apourman/qbs/core/notes/usecases"
	app "github.com/apourman/qbs/core/workflows/usecases"
)

// loose is one loose note, and the items made of it.
type loose struct {
	note    changes.OpenedNote
	refusal notes.Refusal
	failing error
	items   []backlog.Item
	deleted []changes.DeleteNoteInput
}

type open struct{ *loose }

func (l open) Execute(string) (changes.OpenedNote, error) { return l.note, nil }

type create struct{ *loose }

func (l create) Execute(item backlog.Item) (tracking.CreateItemResult, error) {
	if l.failing != nil {
		return tracking.CreateItemResult{}, l.failing
	}
	l.items = append(l.items, item)
	return tracking.CreateItemResult{Item: backlog.Item{"id": "007-idea"}}, nil
}

type remove struct{ *loose }

func (l remove) Execute(input changes.DeleteNoteInput) (notes.Refusal, error) {
	l.deleted = append(l.deleted, input)
	return l.refusal, nil
}

func TestALooseNoteBecomesAnItem(t *testing.T) {
	const path = "loose/Loose notes/idea.md"
	l := &loose{note: changes.OpenedNote{Text: "---\ntags: x\n---\n# Cheaper: shipping\n\nAsk the carrier.\n", Version: "v"}}
	makeItemOfNote := app.NewMakeItemOfNoteUseCase(open{l}, create{l}, remove{l})
	made, err := makeItemOfNote.Execute(app.MakeItemOfNoteInput{Path: path})
	if err != nil || made != (app.MadeItem{ID: "007-idea"}) || len(l.items) != 1 {
		t.Fatalf("%+v %v %v", made, err, l.items)
	}
	if item := l.items[0]; item["title"] != `"Cheaper: shipping"` || item["body"] != "Ask the carrier." {
		t.Errorf("%q", item)
	}
	if want := (changes.DeleteNoteInput{Path: path, Version: "v"}); len(l.deleted) != 1 || l.deleted[0] != want {
		t.Errorf("%+v", l.deleted)
	}
}

func TestAnItemKeepsAHeadingThatIsNotItsTitle(t *testing.T) {
	l := &loose{note: changes.OpenedNote{Text: "---\ntitle: Shipping\n---\n# Ask the carrier\n\nSoon.\n"}}
	makeItemOfNote := app.NewMakeItemOfNoteUseCase(open{l}, create{l}, remove{l})
	if _, err := makeItemOfNote.Execute(app.MakeItemOfNoteInput{Path: "loose/idea.md"}); err != nil || len(l.items) != 1 {
		t.Fatal(err, l.items)
	}
	if item := l.items[0]; item["body"] != "# Ask the carrier\n\nSoon." {
		t.Errorf("%q", item)
	}
}

func TestANoteIsNotLostWhenItsItemCannotBeMade(t *testing.T) {
	input := app.MakeItemOfNoteInput{Path: "loose/idea.md"}
	l := &loose{note: changes.OpenedNote{Text: "idea"}, failing: errors.New("full disk")}
	makeItemOfNote := app.NewMakeItemOfNoteUseCase(open{l}, create{l}, remove{l})
	if _, err := makeItemOfNote.Execute(input); err == nil || len(l.deleted) != 0 {
		t.Error(err, l.deleted)
	}
	l.failing, l.refusal = nil, notes.Changed
	if made, err := makeItemOfNote.Execute(input); err != nil || made.ID == "" || !made.Kept {
		t.Errorf("%+v %v", made, err)
	}
	l.note, l.items = changes.OpenedNote{Refusal: notes.Missing}, nil
	if made, err := makeItemOfNote.Execute(input); err != nil || made.Refusal == "" || l.items != nil {
		t.Errorf("%+v %v", made, err)
	}
}
