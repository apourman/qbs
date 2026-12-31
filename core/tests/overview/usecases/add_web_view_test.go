package usecases_test

import (
	"testing"

	app "github.com/apourman/qbs/core/overview/usecases"
)

type webView struct{ present, added bool }

func (w *webView) Present() (bool, error) { return w.present, nil }
func (w *webView) Add() error             { w.added = true; return nil }

func TestOnlyAYesAddsTheMissingWebView(t *testing.T) {
	for name, c := range map[string]struct{ present, yes, added bool }{
		"there": {true, true, false},
		"yes":   {false, true, true},
		"no":    {false, false, false},
	} {
		view, asked := &webView{present: c.present}, false
		err := app.NewAddWebViewUseCase(view).Execute(app.AddWebViewInput{Ask: func() bool { asked = true; return c.yes }})
		if err != nil || asked == c.present || view.added != c.added {
			t.Errorf("%s: asked %v, added %v, %v", name, asked, view.added, err)
		}
	}
}
