package usecases_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestANoteThatIsTooBigStillShowsWhatItWas(t *testing.T) {
	list := app.NewListVersionsUseCase(&past{files: &files{}, had: map[string][]string{at: {"one"}}, fails: notes.ErrTooBig})
	if versions, err := list.Execute(at); err != nil || versions.Refusal != notes.TooBigToKeep || len(versions.List) != 1 {
		t.Errorf("%+v %v", versions, err)
	}
}
