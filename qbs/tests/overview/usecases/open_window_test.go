package usecases_test

import (
	"slices"
	"testing"

	app "github.com/apourman/qbs/qbs/overview/usecases"
)

type desktop struct{ window bool }

func (d desktop) Window(string) bool              { return d.window }
func (desktop) AddIcon(...string) (string, error) { return "", nil }
func (desktop) Tell(string) error                 { return nil }

type browser struct{ opened []string }

func (b *browser) Open(url string) { b.opened = append(b.opened, url) }

func TestOpenWindowFallsBackToTheBrowser(t *testing.T) {
	for window, want := range map[bool][]string{true: nil, false: {"url"}} {
		b := &browser{}
		app.NewOpenWindowUseCase(desktop{window}, b).Execute("url")
		if !slices.Equal(b.opened, want) {
			t.Errorf("window %v: the browser opened %v, want %v", window, b.opened, want)
		}
	}
}
