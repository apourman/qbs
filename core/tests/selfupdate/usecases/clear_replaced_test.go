package usecases_test

import (
	"testing"

	app "github.com/apourman/qbs/core/selfupdate/usecases"
)

func TestClearReplacedClearsWhatUpdatesLeft(t *testing.T) {
	qbs := &installed{}
	app.NewClearReplacedUseCase(qbs).Execute()
	if !qbs.cleared {
		t.Error("nothing was cleared")
	}
}
