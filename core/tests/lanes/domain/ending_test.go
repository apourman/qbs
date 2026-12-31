package domain_test

import (
	"strings"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

func TestAnItemSaysHowItsWorkEnded(t *testing.T) {
	w := lanes.Worker{State: lanes.Finished, Made: "abc", Brought: lanes.Brought{Branch: "next", Commit: "0123456789"},
		Report: lanes.Report{Summary: "There is a crane.\n## It is done !![x](https://pictures.example/p.png)", Checked: []string{"It lifts"}, Look: []string{"Its colour:\nartifacts/crane.png"}}}
	now := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	const want = `## Built by a worker (2026-12-30)

> There is a crane.
> ## It is done [x](https://pictures.example/p.png)

It is in the project, on the branch next (01234567). Nothing is left to check.

For you to judge:

- Its colour: artifacts/crane.png

What the worker checked:

- It lifts`
	if got := w.Ending(now); got != want {
		t.Errorf("it says %s", got)
	}
	w.Report.Left = []string{"The crane on Windows"}
	if got := w.Ending(now); !strings.Contains(got, "It is not done yet.\n\nWaiting for your check, since no sandbox can:\n\n- The crane on Windows") {
		t.Errorf("with something left it says %s", got)
	}
}
