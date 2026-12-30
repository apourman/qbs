package usecases_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestAFileIsSettledOnlyAsTheUserSawIt(t *testing.T) {
	d := newDesk()
	d.shop.left = []notes.LeftOut{{Path: at, ID: "now"}}
	settle := app.NewSettleLeftOutUseCase(d.copies())
	if refusal, err := settle.Execute(app.SettleLeftOutInput{Project: "shop", Path: at, ID: "before", Save: true}); refusal != notes.OtherNow || err != nil {
		t.Error(refusal, err)
	}
	if refusal, err := settle.Execute(app.SettleLeftOutInput{Project: "shop", Path: at, ID: "now", Save: true}); refusal != "" || err != nil {
		t.Error(refusal, err)
	}
	if refusal, _ := settle.Execute(app.SettleLeftOutInput{Project: "none", Path: at, ID: "now"}); refusal != notes.NoSuchCopy {
		t.Error(refusal)
	}
}
