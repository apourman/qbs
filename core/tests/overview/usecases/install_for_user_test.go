package usecases_test

import (
	"slices"
	"testing"

	app "github.com/apourman/qbs/core/overview/usecases"
)

// home is a fake UserInstallation that keeps what was done to it.
type home struct {
	installed bool
	projects  string // the folder of the icon that is there
	did       []string
}

func (h *home) Find() (string, bool, error) { return "/home/alex/.local/bin/qbs", h.installed, nil }
func (h *home) Projects() (string, error)   { return h.projects, nil }
func (h *home) Put() (bool, error)          { h.did = append(h.did, "put"); return true, nil }
func (h *home) AddIcon(folder string) error { h.did = append(h.did, "icon for "+folder); return nil }
func (h *home) Open(string) (bool, error)   { h.did = append(h.did, "open"); return true, nil }
func (h *home) Notes() string               { return "/home/alex/notes" }
func (h *home) Remove() error               { h.did = append(h.did, "remove"); return nil }

func TestInstallForUserKeepsTheIconsFolderAndRefusesSudo(t *testing.T) {
	for name, c := range map[string]struct {
		home home
		in   app.InstallForUserInput
		did  []string
	}{
		"new":   {home{}, app.InstallForUserInput{Projects: "/home/alex/Projects"}, []string{"put", "icon for /home/alex/Projects", "open"}},
		"again": {home{installed: true, projects: "/home/alex/code"}, app.InstallForUserInput{Projects: "/home/alex/Projects"}, []string{"put", "icon for /home/alex/code", "open"}},
		"sudo":  {home{}, app.InstallForUserInput{BySudo: true}, nil},
	} {
		_, err := app.NewInstallForUserUseCase(&c.home).Execute(c.in)
		if (err != nil) != c.in.BySudo || !slices.Equal(c.home.did, c.did) {
			t.Errorf("%s: %v, and did %q", name, err, c.home.did)
		}
	}
}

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
