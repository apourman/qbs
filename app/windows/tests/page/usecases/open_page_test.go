package usecases_test

import (
	"errors"
	"testing"

	"github.com/apourman/qbs/app/windows/page/domain"
	"github.com/apourman/qbs/app/windows/page/usecases"
)

type fakeQbs struct {
	asked  []domain.Place
	answer domain.Answer
	err    error
}

func (f *fakeQbs) Ask(place domain.Place) (domain.Answer, error) {
	f.asked = append(f.asked, place)
	return f.answer, f.err
}

func TestEveryClickAsksQbsAgain(t *testing.T) {
	const address, started = "http://qbs.localhost:1/?ticket=1", "2026-12-28T10:15:30Z"
	qbs := &fakeQbs{err: errors.New("No such distribution.")}
	openPage := usecases.NewOpenPageUseCase(qbs)
	in := usecases.OpenPageInput{Place: domain.Place{Distribution: "Ubuntu", Program: "/usr/bin/qbs", Folder: "/home/me"}}

	if page := openPage.Execute(in); page != (domain.Page{Says: "No such distribution."}) {
		t.Errorf("a failure: %+v", page)
	}
	qbs.answer, qbs.err = domain.Answer{Contract: 1, Address: address, Started: started}, nil
	if page := openPage.Execute(in); page != (domain.Page{Started: started, Address: address}) {
		t.Errorf("trying again: %+v", page)
	}
	in.Shown = started
	if page := openPage.Execute(in); page != (domain.Page{Started: started}) || len(qbs.asked) != 3 {
		t.Errorf("the same qbs: %+v, asked %d times", page, len(qbs.asked))
	}
}

func TestOnlyAPlaceThatCanBeShownIsAskedFor(t *testing.T) {
	qbs := &fakeQbs{}
	page := usecases.NewOpenPageUseCase(qbs).Execute(usecases.OpenPageInput{Place: domain.Place{Distribution: "Ubuntu", Program: "/usr/bin/qbs"}})
	if page.Says == "" || page.Address != "" || len(qbs.asked) != 0 {
		t.Errorf("a place without a folder: %+v, asked for %v", page, qbs.asked)
	}
}
