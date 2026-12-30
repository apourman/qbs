package usecases_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestAChoiceIsOfOneProject(t *testing.T) {
	d := newDesk()
	choose := app.NewChooseOnlineUseCase(d.copies())
	if refusal, err := choose.Execute(app.ChooseOnlineInput{Project: "shop"}); refusal != "" || err != nil || d.shop.choice != notes.OnlyHere {
		t.Error(refusal, err, d.shop.choice)
	}
	if refusal, _ := choose.Execute(app.ChooseOnlineInput{Project: "none", Online: true}); refusal != notes.NoSuchCopy {
		t.Error(refusal)
	}
}
