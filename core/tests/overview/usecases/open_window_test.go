package usecases_test

import (
	"slices"
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
)

// desktop is one that may show each of the two windows.
type desktop struct{ window, own bool }

func (d desktop) Window(string) bool                                 { return d.window }
func (d desktop) OwnWindow(string) bool                              { return d.own }
func (desktop) OwnWindowRuns() (string, bool)                        { return "", false }
func (desktop) StartMenuIcon() (overview.Icon, bool, error)          { return overview.Icon{}, false, nil }
func (desktop) AddIcon(...string) (string, error)                    { return "", nil }
func (desktop) AddWindowIcon([]byte, string, string) (string, error) { return "", nil }
func (desktop) ReplaceWindow([]byte, string) error                   { return nil }
func (desktop) Tell(string) error                                    { return nil }

type browser struct{ opened []string }

func (b *browser) Open(url string) { b.opened = append(b.opened, url) }

func TestOpenWindowFallsBackToTheBrowser(t *testing.T) {
	in := app.OpenWindowInput{URL: "url", Folder: "/folder"}
	for _, c := range []struct {
		desktop desktop
		in      app.OpenWindowInput
		want    []string
	}{
		{desktop{window: true}, in, nil},
		{desktop{own: true}, in, nil},
		{desktop{}, in, []string{"url"}},
		{desktop{own: true}, app.OpenWindowInput{URL: "url"}, []string{"url"}}, // not wanted
	} {
		b := &browser{}
		app.NewOpenWindowUseCase(c.desktop, b).Execute(c.in)
		if !slices.Equal(b.opened, c.want) {
			t.Errorf("%+v for %+v: the browser opened %v, want %v", c.desktop, c.in, b.opened, c.want)
		}
	}
}
