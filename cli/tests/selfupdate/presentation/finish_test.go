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
	for name, c := range map[string]struct {
		parts finishUpdate
		says  string
		err   error
	}{
		"nothing installed": {nil, "", nil},
		"each": {finishUpdate{{Name: "Windows window", Updated: true}, {Name: "skills", Updated: true, Changed: []string{"ponytail", "tdd"}}, {Name: "agents"}},
			"updated the Windows window\nupdated the skills. ponytail was not updated because you changed it. tdd was not updated because you changed it. qbs sync asks before it replaces what you changed\nthe agents were up to date\n", nil},
		"a window that is current": {finishUpdate{{Name: "Windows window"}}, "the Windows window was up to date\n", nil},
		"one fails": {finishUpdate{{Name: "skills", Err: broken}, {Name: "agents", Updated: true}},
			"could not update the skills: broken?in two\nupdated the agents\n", presentation.ErrPartFailed},
	} {
		var out bytes.Buffer
		err := presentation.Commands{FinishUpdate: c.parts}.Finish(nil, &out)
		if out.String() != c.says || !errors.Is(err, c.err) {
			t.Errorf("%s: it says %q and %v, want %q and %v", name, out.String(), err, c.says, c.err)
		}
	}
	if err := (presentation.Commands{FinishUpdate: finishUpdate{}}).Finish([]string{"1.2.3"}, &bytes.Buffer{}); err == nil {
		t.Error("finish-update took an argument")
	}
}
