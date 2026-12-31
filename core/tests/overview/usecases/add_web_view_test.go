package usecases_test

import (
	"testing"

	app "github.com/apourman/qbs/core/overview/usecases"
)

type webView struct{ present, added bool }

func (w *webView) Present() (bool, error) { return w.present, nil }
func (w *webView) Add() error             { w.added = true; return nil }

func TestOnlyAYesAddsTheMissingWebView(t *testing.T) {
	for name, c := range map[string]struct{ present, yes, asks, added bool }{
		"there":     {present: true, yes: true},
		"not asked": {asks: true},
		"yes":       {yes: true, added: true},
	} {
		view := &webView{present: c.present}
		asks, err := app.NewAddWebViewUseCase(view).Execute(app.AddWebViewInput{Yes: c.yes})
		if err != nil || asks != c.asks || view.added != c.added {
			t.Errorf("%s: asks %v, added %v, %v", name, asks, view.added, err)
		}
	}
}
