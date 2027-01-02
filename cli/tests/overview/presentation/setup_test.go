package presentation_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/overview/presentation"
	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
	domain "github.com/apourman/qbs/core/sandboxes/domain"
	sandboxes "github.com/apourman/qbs/core/sandboxes/usecases"
)

type installation struct{ projects string }

func (i installation) Execute(app.ShowInstallationInput) (app.ShownInstallation, error) {
	return app.ShownInstallation{Folder: `C:\qbs`, Installed: true, Projects: i.projects, Notes: `C:\notes`}, nil
}

// screen keeps what was shown, and answers each box with yes.
type screen struct {
	yes   bool
	boxes []overview.Box
}

func (s *screen) Execute(box overview.Box) (bool, error) {
	s.boxes = append(s.boxes, box)
	return s.yes, nil
}

// progress counts the progress boxes that were opened, and those still open.
type progress struct{ opened, open int }

func (p *progress) Execute(overview.Progress) func() {
	p.opened++
	p.open++
	return func() { p.open-- }
}

type webViewThere struct{}

func (webViewThere) Execute(app.AddWebViewInput) (bool, error) { return false, nil }

type brokenInstall struct{}

func (brokenInstall) Execute(app.InstallQbsInput) (app.InstalledQbs, error) {
	return app.InstalledQbs{}, errors.New("access denied")
}

type nothingToSwitchOn struct{}

func (nothingToSwitchOn) Execute(sandboxes.SwitchOnSandboxesInput) (sandboxes.SwitchedOnSandboxes, error) {
	return sandboxes.SwitchedOnSandboxes{}, nil
}

func TestSetUpInstallsOnlyAfterAYesAndShowsWhyItFailed(t *testing.T) {
	var choices []app.IconChoice
	commands := presentation.Commands{InstallQbs: installing{&choices}, ShowInstallation: installation{t.TempDir()}, SwitchOnSandboxes: nothingToSwitchOn{}, AddWebView: webViewThere{}}
	shown := &progress{}
	commands.ShowProgress = shown
	for _, yes := range []bool{false, true} {
		choices = nil
		s := &screen{yes: yes}
		commands.ShowBox = s
		if err := commands.SetUp(nil, io.Discard); err != nil {
			t.Fatal(err)
		}
		// The icon of a qbs in WSL is asked about in a second box, whose yes takes it.
		want, boxes := []app.IconChoice(nil), 1
		if yes {
			want, boxes = []app.IconChoice{app.AskWhichQbs, app.IconOpensThisQbs}, 2
		}
		if !slices.Equal(choices, want) || len(s.boxes) != boxes || !strings.Contains(s.boxes[0].Says, "Install qbs again") {
			t.Errorf("yes %v: chose %v, showed %+v", yes, choices, s.boxes)
		}
		if yes != (shown.opened > 0) || shown.open != 0 {
			t.Errorf("yes %v: progress boxes %+v", yes, *shown)
		}
		if yes && s.boxes[1].Kind != overview.CarefulQuestion {
			t.Error("Enter takes the icon of the other qbs")
		}
	}
	s := &screen{yes: true}
	commands.InstallQbs, commands.ShowBox = brokenInstall{}, s
	if err := commands.SetUp(nil, io.Discard); err == nil || !strings.Contains(s.boxes[len(s.boxes)-1].Says, "qbs was not installed: access denied") {
		t.Errorf("%v, showed %+v", err, s.boxes)
	}
}

func TestRemovingFromWindowsListAsksFirstAndSaysWhereThingsStay(t *testing.T) {
	for _, yes := range []bool{false, true} {
		s := &screen{yes: yes}
		shown := &progress{}
		commands := presentation.Commands{ShowInstallation: installation{`C:\code`}, ShowBox: s, ShowProgress: shown,
			UninstallQbs: uninstalled{Installed: true, Icon: true, Projects: `C:\code`, Notes: `C:\notes`}}
		if err := commands.Uninstall([]string{"--ask"}, io.Discard); err != nil {
			t.Fatal(err)
		}
		if yes != (len(s.boxes) == 2) || s.boxes[0].Kind != overview.CarefulQuestion {
			t.Fatalf("yes %v: showed %+v", yes, s.boxes)
		}
		if yes != (shown.opened == 1) || shown.open != 0 {
			t.Errorf("yes %v: progress boxes %+v", yes, *shown)
		}
		for _, box := range s.boxes {
			if !strings.Contains(box.Says, `Projects: C:\code`) || !strings.Contains(box.Says, `Notes: C:\notes`) {
				t.Errorf("said %q", box.Says)
			}
		}
	}
}

type linuxInstall struct{ opened bool }

func (l linuxInstall) Execute(in app.InstallForUserInput) (app.InstalledForUser, error) {
	return app.InstalledForUser{Program: "/home/alex/.local/bin/qbs", Projects: in.Projects, OnPath: true, Opened: l.opened}, nil
}

type lacksRight struct{}

func (lacksRight) Execute(context.Context) (sandboxes.ShownSandboxes, error) {
	return sandboxes.ShownSandboxes{Help: domain.NoRight.Help()}, nil
}

func TestSetUpOnLinuxNamesTheOneCommandThatGivesTheMissingRight(t *testing.T) {
	var said strings.Builder
	commands := presentation.Commands{InstallForUser: linuxInstall{opened: true}, ShowSandboxes: lacksRight{}, DefaultProjects: "/home/alex/Projects"}
	if err := commands.SetUp(nil, &said); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Installed qbs in " + filepath.FromSlash("/home/alex/.local/bin"), "opens the projects in /home/alex/Projects", domain.NoRight.Help().What, "    " + `sudo usermod -aG kvm "$USER"` + "\n", "qbs is opening.", "/home/alex/.local/bin/qbs uninstall"} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("said %q, want %q", said.String(), want)
		}
	}
	if err := commands.SetUp([]string{"x"}, io.Discard); err == nil {
		t.Error("setup took an argument")
	}
}
