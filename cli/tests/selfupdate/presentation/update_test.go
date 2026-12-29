package presentation_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/selfupdate/presentation"
	overview "github.com/apourman/qbs/core/overview/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// updateQbs is the use case as a function.
type updateQbs func(version string) (string, error)

func (u updateQbs) Execute(version string) (string, error) { return u(version) }

// part is a part that is installed or not, or that cannot be read.
type part struct {
	installed bool
	err       error
}

func (p part) Execute() (shared.Part, error) { return shared.Part{Installed: p.installed}, p.err }

type window part

func (w window) Execute() (overview.ShownWindow, error) {
	shown := overview.ShownWindow{Here: true}
	shown.Installed = w.installed
	return shown, w.err
}

func TestRunInstallsTheRequestedVersion(t *testing.T) {
	var asked []string
	update := presentation.Commands{ShowWindow: window{}, UpdateQbs: updateQbs(func(version string) (string, error) {
		asked = append(asked, version)
		return "1.2.3", nil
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
	update.UpdateQbs = updateQbs(func(string) (string, error) {
		t.Fatal("updated with two versions")
		return "", nil
	})
	err := update.Run([]string{"1", "2"}, &out)
	if err == nil || !strings.Contains(err.Error(), "update accepts an optional version") {
		t.Errorf("error = %v", err)
	}
}

func TestRunNamesTheCommandsForTheInstalledParts(t *testing.T) {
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
		update := presentation.Commands{Synced: c.synced, ShowWindow: c.window, UpdateQbs: updateQbs(func(string) (string, error) { return "1.2.3", nil })}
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
