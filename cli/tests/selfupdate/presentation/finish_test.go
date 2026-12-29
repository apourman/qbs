package presentation_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/apourman/qbs/cli/selfupdate/presentation"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

type finishUpdate []workflows.FinishedPart

func (f finishUpdate) Execute() []workflows.FinishedPart { return f }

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
