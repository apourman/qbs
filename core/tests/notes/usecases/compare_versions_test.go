package usecases_test

import (
	"slices"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestAVersionComparedWithNoNoteIsAllNewOrAllGone(t *testing.T) {
	compare := app.NewCompareVersionsUseCase(&past{texts: map[string]string{"one": "text"}})
	for input, want := range map[app.CompareVersionsInput]notes.Change{
		{To: "one"}:   {Kind: notes.Added, Text: "text"},
		{From: "one"}: {Kind: notes.Removed, Text: "text"},
	} {
		if changes, refusal, err := compare.Execute(input); err != nil || refusal != "" || !slices.Equal(changes, []notes.Change{want}) {
			t.Errorf("%+v: %v %q %v", input, changes, refusal, err)
		}
	}
	if _, refusal, err := compare.Execute(app.CompareVersionsInput{From: "one", To: "unknown"}); err != nil || refusal != notes.NoSuchPast {
		t.Error(refusal, err)
	}
}
