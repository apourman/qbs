package presentation_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/apourman/qbs/cli/selfupdate/presentation"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

type finishUpdate []workflows.FinishedPart

func (f finishUpdate) Execute(report func(string)) []workflows.FinishedPart {
	for _, part := range f {
		if part.Updated {
			report(part.Name)
		}
	}
	return f
}

func TestFinishPrintsALineForEachPart(t *testing.T) {
	broken := errors.New("broken\nin two")
	for name, c := range map[string]struct {
		parts finishUpdate
		says  string
		doing string
		err   error
	}{
		"nothing installed": {nil, "", "", nil},
		"each": {finishUpdate{{Name: "Windows window", Updated: true}, {Name: "skills", Updated: true, Changed: []string{"ponytail", "tdd"}}, {Name: "agents"}},
			"updated the Windows window\nupdated the skills. ponytail was not updated because you changed it. tdd was not updated because you changed it. qbs sync asks before it replaces what you changed\nthe agents were up to date\n", "updating the Windows window\nupdating the skills\n", nil},
		"a window that is current": {finishUpdate{{Name: "Windows window"}}, "the Windows window was up to date\n", "", nil},
		"one fails": {finishUpdate{{Name: "skills", Err: broken}, {Name: "agents", Updated: true}},
			"could not update the skills: broken?in two\nupdated the agents\n", "updating the agents\n", presentation.ErrPartFailed},
		"Windows takes the window for a virus": {finishUpdate{{Name: "Windows window", Err: fmt.Errorf("replace it: %w", shared.TakenForVirus{Err: broken})}},
			"could not update the Windows window: Windows took the new one for a virus. The earlier one is still there and works. Try again later\n", "", presentation.ErrPartFailed},
	} {
		var out, doing bytes.Buffer
		err := presentation.Commands{FinishUpdate: c.parts}.Finish(nil, &out, &doing)
		if out.String() != c.says || doing.String() != c.doing || !errors.Is(err, c.err) {
			t.Errorf("%s: it says %q, %q and %v, want %q, %q and %v", name, out.String(), doing.String(), err, c.says, c.doing, c.err)
		}
	}
	if err := (presentation.Commands{FinishUpdate: finishUpdate{}}).Finish([]string{"1.2.3"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Error("finish-update took an argument")
	}
}
