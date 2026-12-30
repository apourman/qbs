package usecases_test

import (
	"testing"

	app "github.com/apourman/qbs/core/selfupdate/usecases"
)

func TestClearReplacedQbsClearsWhatUpdatesLeft(t *testing.T) {
	qbs := &installed{}
	app.NewClearReplacedQbsUseCase(qbs).Execute()
	if !qbs.cleared {
		t.Error("nothing was cleared")
	}
}
