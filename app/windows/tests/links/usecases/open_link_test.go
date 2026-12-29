package usecases_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/app/windows/links/domain"
	"github.com/apourman/qbs/app/windows/links/usecases"
)

type fakeBrowser struct {
	opened []domain.Link
	fails  error
}

func (f *fakeBrowser) Open(link domain.Link) error {
	f.opened = append(f.opened, link)
	return f.fails
}

func TestOnlyThePageOfQbsOpensSites(t *testing.T) {
	browser := &fakeBrowser{}
	openLink := usecases.NewOpenLinkUseCase(browser)
	ask := usecases.OpenLinkInput{Qbs: domain.Qbs{Address: "http://qbs.localhost:1/?ticket=1"}, Page: "http://qbs.localhost:1/", Link: "https://github.com/me/tool"}

	if says := openLink.Execute(ask); says != "" || !slices.Equal(browser.opened, []domain.Link{ask.Link}) {
		t.Errorf("opened %v, and said %q", browser.opened, says)
	}
	elsewhere, program := ask, ask
	elsewhere.Page = "https://example.com/"
	program.Link = "file:///C:/Windows/System32/calc.exe"
	if openLink.Execute(elsewhere) == "" || openLink.Execute(program) == "" || len(browser.opened) != 1 {
		t.Errorf("another page or a program was not refused: opened %v", browser.opened)
	}
	ownFile := ask
	ownFile.Page = "null"
	if openLink.Execute(ownFile) == "" || len(browser.opened) != 1 {
		t.Errorf("a file of the user's own was not refused: opened %v", browser.opened)
	}

	browser.fails = errors.New("no browser")
	if says := openLink.Execute(ask); !strings.Contains(says, "no browser") {
		t.Errorf("a browser that does not open was told as %q", says)
	}
}
