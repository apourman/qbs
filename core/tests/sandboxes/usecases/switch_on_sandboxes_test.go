package usecases_test

import (
	"testing"

	"github.com/apourman/qbs/core/sandboxes/domain"
	"github.com/apourman/qbs/core/sandboxes/usecases"
)

type windowsPart struct {
	lack     domain.Lack
	switched bool
}

func (w *windowsPart) Lacks() domain.Lack { return w.lack }
func (w *windowsPart) SwitchOn() error    { w.switched = true; return nil }

func TestOnlyAYesSwitchesOnTheMissingPartOfWindows(t *testing.T) {
	for name, c := range map[string]struct {
		lack          domain.Lack
		yes, asks, on bool
	}{
		"there":          {lack: "", yes: true},
		"something else": {lack: domain.NoVirtualization, yes: true},
		"not asked":      {lack: domain.NoHypervisor, asks: true},
		"yes":            {lack: domain.NoHypervisor, yes: true, on: true},
	} {
		windows := &windowsPart{lack: c.lack}
		done, err := usecases.NewSwitchOnSandboxesUseCase(windows).Execute(usecases.SwitchOnSandboxesInput{Yes: c.yes})
		if err != nil || done.Asks != c.asks || (done.Help.What != "") != c.asks || done.On != c.on || windows.switched != c.on {
			t.Errorf("%s: %+v, switched %v, %v", name, done, windows.switched, err)
		}
	}
}
