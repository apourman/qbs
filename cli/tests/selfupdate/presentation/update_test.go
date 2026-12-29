package presentation_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/selfupdate/presentation"
	overview "github.com/apourman/qbs/core/overview/usecases"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	app "github.com/apourman/qbs/core/selfupdate/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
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

func (h handOver) Execute() app.HandedOver { return app.HandedOver(h) }

type finishUpdate []workflows.FinishedPart

func (f finishUpdate) Execute() []workflows.FinishedPart { return f }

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

func (w window) Execute() (overview.ShownWindow, error) {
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
	const lines = "updated the skills\n"
	for name, c := range map[string]struct {
		args   []string
		qbs    updateQbs
		rest   handOver
		says   string
		refuse string
	}{
		"all of it":           {nil, replaced, handOver{Lines: lines}, "updated qbs to 1.2.3\n" + lines, ""},
		"the latest already":  {nil, latest, handOver{Lines: lines}, "qbs 1.2.3 is the latest version already\n" + lines, ""},
		"a part failed":       {nil, replaced, handOver{lines, selfupdate.FinishedInPart}, "updated qbs to 1.2.3\n" + lines, "run qbs update again to finish"},
		"with sudo":           {nil, replaced, handOver{Finish: selfupdate.NotAsRoot}, "updated qbs to 1.2.3\nTo update the skills, agents and shared instructions, run qbs update again without sudo.\n", ""},
		"a version with sudo": {[]string{"1.2.3"}, replaced, handOver{Finish: selfupdate.NotAsRoot}, "updated qbs to 1.2.3\nTo update the skills, agents and shared instructions, run qbs sync without sudo.\n", ""},
		"needs sudo":          {nil, unwritable, handOver{Lines: lines}, "", "run it again with sudo"},
	} {
		var out bytes.Buffer
		err := presentation.Commands{UpdateQbs: c.qbs, HandOverUpdate: c.rest}.Run(c.args, &out)
		if out.String() != c.says || (err == nil) != (c.refuse == "") || err != nil && !strings.HasSuffix(err.Error(), c.refuse) {
			t.Errorf("%s: it says %q and %v, want %q and %q", name, out.String(), err, c.says, c.refuse)
		}
	}
}

func TestFinishPrintsALineForEachPart(t *testing.T) {
	broken := errors.New("broken\nin two")
	const icon = "the Windows window is older than qbs; to update it, run qbs app --icon <folder> with the folder that your icon opens\n"
	for name, c := range map[string]struct {
		parts  finishUpdate
		window window
		says   string
		err    error
	}{
		"nothing installed": {nil, window{}, "", nil},
		"each": {finishUpdate{{Name: "skills", Updated: true, Changed: []string{"ponytail", "tdd"}}, {Name: "agents"}}, window{installed: true, behind: true},
			"updated the skills. ponytail was not updated because you changed it. tdd was not updated because you changed it. qbs sync asks before it replaces what you changed\nthe agents were up to date\n" + icon, nil},
		"one fails": {finishUpdate{{Name: "skills", Err: broken}, {Name: "agents", Updated: true}}, window{installed: true},
			"could not update the skills: broken?in two\nupdated the agents\n", presentation.ErrPartFailed},
		"the window cannot be read": {nil, window{behind: true, err: broken}, "", nil},
	} {
		var out bytes.Buffer
		err := presentation.Commands{FinishUpdate: c.parts, ShowWindow: c.window}.Finish(nil, &out)
		if out.String() != c.says || !errors.Is(err, c.err) {
			t.Errorf("%s: it says %q and %v, want %q and %v", name, out.String(), err, c.says, c.err)
		}
	}
	if err := (presentation.Commands{FinishUpdate: finishUpdate{}, ShowWindow: window{}}).Finish([]string{"1.2.3"}, &bytes.Buffer{}); err == nil {
		t.Error("finish-update took an argument")
	}
}
