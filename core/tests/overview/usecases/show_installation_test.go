package usecases_test

import (
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
)

func TestInstallingAgainKeepsTheFolderThatTheIconOpens(t *testing.T) {
	for name, c := range map[string]struct {
		icon overview.Icon
		want string
	}{
		"no icon":       {overview.Icon{}, `C:\new`},
		"window":        {overview.Icon{Target: installedIn + `\qbs-window.exe`, Arguments: `"C:\my code"`}, `C:\my code`},
		"a whole drive": {overview.Icon{Target: installedIn + `\qbs-window.exe`, Arguments: `"C:\\"`}, `C:\`},
		"browser":       {overview.Icon{Target: installedIn + `\qbs.exe`, Arguments: `"app" "--from-icon" "C:\old"`}, `C:\old`},
		"WSL's":         {wslIcon, `C:\new`},
	} {
		shown, err := app.NewShowInstallationUseCase(&computer{icon: c.icon}).Execute(app.ShowInstallationInput{Projects: `C:\new`})
		if err != nil || shown.Projects != c.want || shown.Notes != notesIn || shown.Folder != installedIn {
			t.Errorf("%s: %+v, %v", name, shown, err)
		}
	}
}
