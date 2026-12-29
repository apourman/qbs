package usecases_test

import (
	"slices"
	"testing"

	"github.com/apourman/qbs/window/links/domain"
	"github.com/apourman/qbs/window/links/usecases"
)

type fakeBrowser struct{ opened []domain.Link }

func (f *fakeBrowser) Open(link domain.Link) error {
	f.opened = append(f.opened, link)
	return nil
}

func TestOnlyThePageOfQbsOpensSites(t *testing.T) {
	browser := &fakeBrowser{}
	openLink := usecases.NewOpenLinkUseCase(browser)
	ask := usecases.OpenLinkInput{Qbs: domain.Qbs{Address: "http://qbs.localhost:1/?ticket=1"}, Page: "http://qbs.localhost:1/", Link: "https://github.com/me/tool"}

	if err := openLink.Execute(ask); err != nil || !slices.Equal(browser.opened, []domain.Link{ask.Link}) {
		t.Errorf("opened %v, %v", browser.opened, err)
	}
	elsewhere, program := ask, ask
	elsewhere.Page = "https://example.com/"
	program.Link = "file:///C:/Windows/System32/calc.exe"
	if openLink.Execute(elsewhere) == nil || openLink.Execute(program) == nil || len(browser.opened) != 1 {
		t.Errorf("another page or a program was not refused: opened %v", browser.opened)
	}
}
