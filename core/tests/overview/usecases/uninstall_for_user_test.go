package usecases_test

import (
	"testing"

	app "github.com/apourman/qbs/core/overview/usecases"
)

func TestUninstallForUserTouchesOnlyWhatSetupInstalled(t *testing.T) {
	for _, installed := range []bool{false, true} {
		h := home{installed: installed, projects: "/home/alex/code"}
		done, err := app.NewUninstallForUserUseCase(&h).Execute()
		want := app.UninstalledQbs{Linux: true}
		if installed {
			want = app.UninstalledQbs{Installed: true, Linux: true, Projects: "/home/alex/code", Notes: "/home/alex/notes"}
		}
		if err != nil || done != want || (len(h.did) == 1) != installed {
			t.Errorf("installed %v: %+v, %v, and did %q", installed, done, err, h.did)
		}
	}
}
