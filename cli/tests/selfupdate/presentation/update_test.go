package presentation_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/selfupdate/presentation"
	overview "github.com/apourman/qbs/core/overview/usecases"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	app "github.com/apourman/qbs/core/selfupdate/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// updateQbs is the use case as a function.
type updateQbs func(version string) (app.UpdatedQbs, error)

func (u updateQbs) Execute(version string) (app.UpdatedQbs, error) { return u(version) }

// replaced installs 1.2.3, whatever is asked for.
func replaced(string) (app.UpdatedQbs, error) {
	return app.UpdatedQbs{Version: "1.2.3", Replaced: true}, nil
}

// handOver is what came of the rest.
type handOver app.HandedOver

func (h handOver) Execute(func(string)) app.HandedOver { return app.HandedOver(h) }

// part is a part that is installed or not, or that cannot be read.
type part struct {
	installed bool
	err       error
}

func (p part) Execute() (shared.Part, error) { return shared.Part{Installed: p.installed}, p.err }

type window struct {
	installed, behind bool
	err               error
}

func (w window) Execute(string) (overview.ShownWindow, error) {
	shown := overview.ShownWindow{Here: true}
	shown.Installed, shown.Behind = w.installed, w.behind
	return shown, w.err
}

func TestRunInstallsTheRequestedVersion(t *testing.T) {
	var asked []string
	update := presentation.Commands{HandOverUpdate: handOver{}, UpdateQbs: updateQbs(func(version string) (app.UpdatedQbs, error) {
		asked = append(asked, version)
		return replaced(version)
	})}
	var out bytes.Buffer
	for _, args := range [][]string{{}, {"v1.2.3"}} {
		if err := update.Run(args, &out); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(asked, ",") != ",v1.2.3" {
		t.Errorf("asked for %q", asked)
	}
	if out.String() != "updated qbs to 1.2.3\nupdated qbs to 1.2.3\n" {
		t.Errorf("output = %q", out.String())
	}
	update.UpdateQbs = updateQbs(func(string) (app.UpdatedQbs, error) {
		t.Fatal("updated with two versions")
		return app.UpdatedQbs{}, nil
	})
	err := update.Run([]string{"1", "2"}, &out)
	if err == nil || !strings.Contains(err.Error(), "update accepts an optional version") {
		t.Errorf("error = %v", err)
	}
}

func TestRunNamesTheCommandsThatAQbsWhichCannotFinishLeaves(t *testing.T) {
	const sync, icon = "qbs sync", "qbs app --icon <folder>"
	unread := errors.New("unreadable")
	for name, c := range map[string]struct {
		synced []presentation.ComparePart
		window window
		names  []string
	}{
		"nothing":          {[]presentation.ComparePart{part{}, part{}}, window{}, nil},
		"one that syncs":   {[]presentation.ComparePart{part{}, part{installed: true}, part{installed: true}}, window{}, []string{sync}},
		"the window":       {[]presentation.ComparePart{part{}}, window{installed: true}, []string{icon}},
		"both":             {[]presentation.ComparePart{part{installed: true}}, window{installed: true}, []string{sync, icon}},
		"none can be read": {[]presentation.ComparePart{part{err: unread}}, window{err: unread}, nil},
	} {
		var out bytes.Buffer
		update := presentation.Commands{Synced: c.synced, ShowWindow: c.window, UpdateQbs: updateQbs(replaced), HandOverUpdate: handOver{Finish: selfupdate.Unfinished}}
		if err := update.Run(nil, &out); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		_, sentence, _ := strings.Cut(out.String(), "updated qbs to 1.2.3\n")
		if (sentence == "") != (c.names == nil) || strings.Count(sentence, "qbs ") != len(c.names) {
			t.Errorf("%s: it ends with %q, want it to name %q", name, sentence, c.names)
		}
		for _, command := range c.names {
			if !strings.Contains(sentence, command) {
				t.Errorf("%s: %q does not name %s", name, sentence, command)
			}
		}
	}
}

func TestRunSaysHowFarTheUpdateCame(t *testing.T) {
	latest := func(string) (app.UpdatedQbs, error) { return app.UpdatedQbs{Version: "1.2.3"}, nil }
	unwritable := func(string) (app.UpdatedQbs, error) {
		return app.UpdatedQbs{}, fmt.Errorf("create updated qbs: %w", fs.ErrPermission)
	}
	virus := func(string) (app.UpdatedQbs, error) {
		return app.UpdatedQbs{}, fmt.Errorf("replace qbs executable: %w", shared.TakenForVirus{Err: errors.New("no")})
	}
	const lines = "updated the skills\n"
	again := "run it again with sudo"
	if runtime.GOOS == "windows" {
		again = "run it again in a terminal that you open as administrator"
	}
	for name, c := range map[string]struct {
		args   []string
		qbs    updateQbs
		rest   handOver
		window window
		says   string
		refuse string
	}{
		"all of it":                        {nil, replaced, handOver{Lines: lines}, window{}, "updated qbs to 1.2.3\n" + lines, ""},
		"the latest already":               {nil, latest, handOver{Lines: lines}, window{}, "qbs 1.2.3 is the latest version already\n" + lines, ""},
		"a beta":                           {nil, func(string) (app.UpdatedQbs, error) { return app.UpdatedQbs{Version: "1.3.0-beta.1"}, nil }, handOver{Lines: lines}, window{}, "qbs 1.3.0-beta.1 is a beta, and the release after it is not out yet\n" + lines, ""},
		"a part failed":                    {nil, replaced, handOver{lines, selfupdate.FinishedInPart}, window{}, "updated qbs to 1.2.3\n" + lines, "run qbs update again to finish"},
		"with sudo":                        {nil, replaced, handOver{Finish: selfupdate.NotAsRoot}, window{}, "updated qbs to 1.2.3\nTo update the skills, agents and shared instructions, run qbs update again without sudo.\n", ""},
		"a version with sudo":              {[]string{"1.2.3"}, replaced, handOver{Finish: selfupdate.NotAsRoot}, window{}, "updated qbs to 1.2.3\nTo update the skills, agents and shared instructions, run qbs sync without sudo.\n", ""},
		"sudo and a window":                {nil, replaced, handOver{Finish: selfupdate.NotAsRoot}, window{installed: true}, "updated qbs to 1.2.3\nTo update the skills, agents, shared instructions and Windows window, run qbs update again without sudo.\n", ""},
		"a version with sudo and a window": {[]string{"1.2.3"}, replaced, handOver{Finish: selfupdate.NotAsRoot}, window{installed: true}, "updated qbs to 1.2.3\nTo finish updating without sudo, run qbs sync for the skills, agents and shared instructions, and qbs app --icon <folder> for the Windows window, with the folder that your icon opens.\n", ""},
		"sudo and a silent Windows":        {[]string{"1.2.3"}, replaced, handOver{Finish: selfupdate.NotAsRoot}, window{installed: true, err: errors.New("unreadable")}, "updated qbs to 1.2.3\nTo update the skills, agents and shared instructions, run qbs sync without sudo.\n", ""},
		"needs sudo":                       {nil, unwritable, handOver{Lines: lines}, window{}, "", again},
		"Windows takes it for a virus":     {nil, virus, handOver{Lines: lines}, window{}, "", selfupdate.TakenForVirus},
		"and does so once it is there":     {nil, replaced, handOver{Finish: selfupdate.PutBack}, window{}, "updated qbs to 1.2.3\n", selfupdate.TakenForVirus},
	} {
		var out bytes.Buffer
		err := presentation.Commands{UpdateQbs: c.qbs, HandOverUpdate: c.rest, ShowWindow: c.window}.Run(c.args, &out)
		if out.String() != c.says || (err == nil) != (c.refuse == "") || err != nil && !strings.HasSuffix(err.Error(), c.refuse) {
			t.Errorf("%s: it says %q and %v, want %q and %q", name, out.String(), err, c.says, c.refuse)
		}
	}
}

type atWork []string

func (a atWork) Execute() []string { return a }

func TestRunAsksBeforeItInterruptsWhoIsAtWork(t *testing.T) {
	const words = "1 worker is at work."
	for name, c := range map[string]struct {
		work    atWork
		answer  string
		updates bool
	}{
		"nobody":    {nil, "", true},
		"yes":       {atWork{words}, "y\n", true},
		"no":        {atWork{words}, "n\n", false},
		"enter":     {atWork{words}, "\n", false},
		"no answer": {atWork{words}, "", false},
	} {
		updated := false
		var out bytes.Buffer
		update := presentation.Commands{FindWork: c.work, Input: strings.NewReader(c.answer), HandOverUpdate: handOver{}, UpdateQbs: updateQbs(func(version string) (app.UpdatedQbs, error) {
			updated = true
			return replaced(version)
		})}
		if err := update.Run(nil, &out); err != nil {
			t.Fatal(name, err)
		}
		if updated != c.updates {
			t.Errorf("%s: updated is %v", name, updated)
		}
		if asked := strings.Contains(out.String(), words) && strings.Contains(out.String(), "Update now?"); asked != (c.work != nil) {
			t.Errorf("%s: it says %q", name, out.String())
		}
	}
}
