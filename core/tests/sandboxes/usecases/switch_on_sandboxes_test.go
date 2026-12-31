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
		lack       domain.Lack
		yes, asked bool
	}{
		"there":          {"", true, false},
		"something else": {domain.NoVirtualization, true, false},
		"yes":            {domain.NoHypervisor, true, true},
		"no":             {domain.NoHypervisor, false, true},
	} {
		windows, asked := &windowsPart{lack: c.lack}, false
		on, err := usecases.NewSwitchOnSandboxesUseCase(windows).Execute(usecases.SwitchOnSandboxesInput{Ask: func(help domain.Help) bool {
			asked = help.What != ""
			return c.yes
		}})
		if err != nil || asked != c.asked || on != (c.asked && c.yes) || windows.switched != on {
			t.Errorf("%s: asked %v, on %v, switched %v, %v", name, asked, on, windows.switched, err)
		}
	}
}
