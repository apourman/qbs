package usecases_test

import (
	"slices"
	"testing"

	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestAProjectThatIsShownIsNotLost(t *testing.T) {
	lost, err := app.NewListLostNotesUseCase(histories{kept: []string{"gone", "shown"}}).Execute([]string{"shown"})
	if err != nil || !slices.Equal(lost, []string{"gone"}) {
		t.Error(lost, err)
	}
}
