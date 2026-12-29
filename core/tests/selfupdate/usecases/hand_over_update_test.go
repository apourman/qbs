package usecases_test

import (
	"testing"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	app "github.com/apourman/qbs/core/selfupdate/usecases"
)

func TestHandOverUpdateTellsAFailureFromAQbsThatCannotFinish(t *testing.T) {
	for _, c := range []struct {
		status int
		want   selfupdate.Finish
	}{
		{0, selfupdate.Finished},
		{selfupdate.PartFailed, selfupdate.FinishedInPart},
		{1, selfupdate.Unfinished},  // the command is unknown there
		{2, selfupdate.Unfinished},  // it broke off
		{-1, selfupdate.Unfinished}, // it did not start
	} {
		got := app.NewHandOverUpdateUseCase(&installed{status: c.status}).Execute()
		if want := (app.HandedOver{Lines: "updated the skills\n", Finish: c.want}); got != want {
			t.Errorf("status %d: %+v, want %+v", c.status, got, want)
		}
	}
	qbs := &installed{bySudo: true}
	if got := app.NewHandOverUpdateUseCase(qbs).Execute(); got != (app.HandedOver{Finish: selfupdate.NotAsRoot}) || qbs.finished != 0 {
		t.Errorf("with sudo: %+v, started %d times", got, qbs.finished)
	}
}
