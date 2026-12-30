package presentation_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/overview/presentation"
	app "github.com/apourman/qbs/core/overview/usecases"
)

// installing answers as an install does where a qbs in WSL has the icon.
type installing struct{ choices *[]app.IconChoice }

func (i installing) Execute(in app.InstallQbsInput) (app.InstalledQbs, error) {
	*i.choices = append(*i.choices, in.Icon)
	return app.InstalledQbs{WSL: "Ubuntu", Asks: in.Icon == app.AskWhichQbs, Folder: "folder of qbs"}, nil
}

func TestAppIconOnWindowsAsksWhichQbsTheIconOpens(t *testing.T) {
	folder := t.TempDir()
	cwd := func() (string, error) { return folder, nil }
	for answer, want := range map[string]struct {
		choice app.IconChoice
		says   string
	}{
		"y\n":   {app.IconOpensThisQbs, "qbs in Ubuntu still opens with: qbs app --window"},
		"YES\n": {app.IconOpensThisQbs, "Added qbs to the Windows Start menu"},
		"n\n":   {app.IconStaysWithWSL, "still opens qbs in Ubuntu. This qbs opens with: qbs app --window"},
		"":      {app.IconStaysWithWSL, "still opens qbs in Ubuntu"}, // nobody there to ask
	} {
		var choices []app.IconChoice
		var said strings.Builder
		commands := presentation.Commands{FindBacklog: noProject{}, InstallQbs: installing{&choices}, Input: strings.NewReader(answer)}
		if err := commands.Run([]string{"--icon", folder}, cwd, &said); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(choices, []app.IconChoice{app.AskWhichQbs, want.choice}) || !strings.Contains(said.String(), want.says) ||
			!strings.Contains(said.String(), "[y/N]") || !strings.Contains(said.String(), "qbs uninstall") {
			t.Errorf("answered %q: chose %v and said %q", answer, choices, said.String())
		}
	}
}

type uninstalled app.UninstalledQbs

func (u uninstalled) Execute() (app.UninstalledQbs, error) { return app.UninstalledQbs(u), nil }

type failedUninstall struct{}

func (failedUninstall) Execute() (app.UninstalledQbs, error) {
	return app.UninstalledQbs{}, errors.New("access denied")
}

func TestUninstallSaysWhatWentAndWhatStays(t *testing.T) {
	for name, c := range map[string]struct {
		uninstall presentation.UninstallQbs
		says      string
	}{
		"all":        {uninstalled{Installed: true}, "its PATH entry and its icon.\nYour projects and notes are where they were"},
		"WSL's icon": {uninstalled{Installed: true, WSL: "Ubuntu"}, "opens qbs in Ubuntu, so it stays"},
		"nothing":    {uninstalled{}, "nothing to take away"},
		"elsewhere":  {nil, "this is not Windows"},
		"failed":     {failedUninstall{}, "access denied"},
	} {
		var said strings.Builder
		err := presentation.Commands{UninstallQbs: c.uninstall}.Uninstall(nil, &said)
		if err != nil {
			said.WriteString(err.Error())
		}
		if !strings.Contains(said.String(), c.says) {
			t.Errorf("%s: said %q, want %q", name, said.String(), c.says)
		}
	}
}
