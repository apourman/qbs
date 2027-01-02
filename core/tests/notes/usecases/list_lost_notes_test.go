package usecases_test

import (
	"slices"
	"testing"

	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestAProjectThatIsShownIsNotLost(t *testing.T) {
	lost, err := app.NewListLostNotesUseCase(histories{kept: []string{"gone", "shown"}}).Execute(app.ListLostNotesInput{Shown: []string{"shown"}})
	if err != nil || !slices.Equal(lost, []string{"gone"}) {
		t.Error(lost, err)
	}
}

func TestAnEmptyProjectIsLostOnlyOnceANoteOfItIsDeleted(t *testing.T) {
	kept := histories{kept: []string{"emptied", "new"}, deleted: "emptied"}
	lost, err := app.NewListLostNotesUseCase(kept).Execute(app.ListLostNotesInput{Empty: []string{"emptied", "never kept", "new"}})
	if err != nil || !slices.Equal(lost, []string{"emptied"}) {
		t.Error(lost, err)
	}
}
