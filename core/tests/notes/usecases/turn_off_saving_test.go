package usecases_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestTurningSavingOffKeepsWhereItWasAndDropsItsProblem(t *testing.T) {
	saved := targets{notes.OnGitHub: {Repository: "me/qbs-notes", Problem: "No."}}
	off := app.NewTurnOffSavingUseCase(saved)
	if refusal, err := off.Execute(notes.OnGitHub); refusal != "" || err != nil {
		t.Fatal(refusal, err)
	}
	if at := saved[notes.OnGitHub]; !at.Off || at.Problem != "" || at.Repository != "me/qbs-notes" {
		t.Errorf("it is %+v", at)
	}
	if refusal, _ := off.Execute("elsewhere"); refusal != notes.NoSuchPlace {
		t.Error(refusal)
	}
}
