package usecases_test

import (
	"errors"
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
)

// installedWindow is what reading this computer's window finds.
type installedWindow struct {
	window overview.Window
	here   bool
	err    error
}

func (w installedWindow) Read() (overview.Window, bool, error) { return w.window, w.here, w.err }

func TestShowWindowSaysWhetherItIsOlderThanQbs(t *testing.T) {
	older, silent := overview.Window{Installed: true, Version: "1.1.0"}, errors.New("Windows says nothing")
	for name, c := range map[string]struct {
		window installedWindow
		want   app.ShownWindow
	}{
		"older":         {installedWindow{window: older, here: true}, app.ShownWindow{Here: true, Window: older, Behind: true}},
		"not there":     {installedWindow{here: true}, app.ShownWindow{Here: true}},
		"outside WSL":   {installedWindow{}, app.ShownWindow{}},
		"Windows fails": {installedWindow{here: true, err: silent}, app.ShownWindow{Here: true}},
	} {
		got, err := app.NewShowWindowUseCase(c.window, "1.2.0").Execute()
		if got != c.want || !errors.Is(err, c.window.err) {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, c.want)
		}
	}
}
