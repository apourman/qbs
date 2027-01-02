package usecases_test

import (
	"slices"
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
)

func TestUninstallQbsLeavesAnIconThatIsNotItsOwn(t *testing.T) {
	ours := overview.Icon{Target: installedIn + `\qbs-window.exe`, Arguments: `"C:\code"`}
	for name, c := range map[string]struct {
		computer computer
		did      []string
		want     app.UninstalledQbs
	}{
		"installed":      {computer{installed: true, icon: ours}, []string{"remove, icon too: true"}, app.UninstalledQbs{Installed: true, Icon: true, Projects: `C:\code`, Notes: notesIn}},
		"WSL's icon":     {computer{installed: true, icon: wslIcon}, []string{"remove, icon too: false"}, app.UninstalledQbs{Installed: true, WSL: "Ubuntu", Notes: notesIn}},
		"only the icon":  {computer{icon: ours}, []string{"remove, icon too: true"}, app.UninstalledQbs{Installed: true, Icon: true, Projects: `C:\code`, Notes: notesIn}},
		"no icon":        {computer{installed: true}, []string{"remove, icon too: false"}, app.UninstalledQbs{Installed: true, Notes: notesIn}},
		"nothing at all": {computer{icon: wslIcon}, nil, app.UninstalledQbs{}},
	} {
		done, err := app.NewUninstallQbsUseCase(&c.computer).Execute()
		if err != nil || done != c.want || !slices.Equal(c.computer.did, c.did) {
			t.Errorf("%s: %+v, %v, and did %q", name, done, err, c.computer.did)
		}
	}
}
