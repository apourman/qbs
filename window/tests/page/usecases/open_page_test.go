package usecases_test

import (
	"testing"

	"github.com/apourman/qbs/window/page/domain"
	"github.com/apourman/qbs/window/page/usecases"
)

type fakeQbs struct{ asked []domain.Place }

func (f *fakeQbs) Address(place domain.Place) (string, error) {
	f.asked = append(f.asked, place)
	return "http://qbs.localhost:1/?ticket=1", nil
}

func TestOnlyAPlaceThatCanBeShownIsAskedFor(t *testing.T) {
	qbs := &fakeQbs{}
	openPage := usecases.NewOpenPageUseCase(qbs)
	place := domain.Place{Distribution: "Ubuntu", Program: "/usr/bin/qbs", Folder: "/home/me"}

	if address, err := openPage.Execute(place); err != nil || address != "http://qbs.localhost:1/?ticket=1" {
		t.Errorf("got %q, %v", address, err)
	}
	place.Folder = ""
	if _, err := openPage.Execute(place); err == nil || len(qbs.asked) != 1 {
		t.Errorf("a place without a folder: %v, asked for %v", err, qbs.asked)
	}
}
