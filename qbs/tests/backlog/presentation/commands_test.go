package presentation_test

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/apourman/qbs/qbs/backlog/presentation"
)

// workspace has its primary checkout at root.
type workspace struct{ root string }

func (w workspace) Execute(string) (root, items string, err error) {
	return w.root, w.root + "/.backlog/items", nil
}

func TestBacklogOpensTheBoardOfThePrimaryCheckout(t *testing.T) {
	for args, want := range map[string]string{
		"":     "opened /repos/one",
		"4317": "Ports are no longer used; opening the board.\nopened /repos/one",
	} {
		var out strings.Builder
		commands := presentation.Commands{FindBacklog: workspace{"/repos/one"}, OpenBoard: func(root string, stdout io.Writer) error {
			_, err := fmt.Fprint(stdout, "opened "+root)
			return err
		}}
		err := commands.Run(strings.Fields(args), func() (string, error) { return "/repos/one-worktree", nil }, &out)
		if err != nil || out.String() != want {
			t.Errorf("qbs backlog %s said %q, %v, want %q", args, out.String(), err, want)
		}
	}
}
