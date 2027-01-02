package usecases_test

import (
	"testing"

	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestANoteDeletedThisMomentIsListed(t *testing.T) {
	deleted, err := app.NewListDeletedNotesUseCase(&looked{}).Execute()
	if err != nil || len(deleted.List) != 1 {
		t.Error(deleted, err)
	}
}
