package presentation_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/backlog/presentation"
	"github.com/apourman/qbs/core/backlog/data"
	"github.com/apourman/qbs/core/backlog/usecases"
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

func TestRunRejectsBadArgsBeforeReadingTheDirectory(t *testing.T) {
	cwd := func() (string, error) {
		t.Fatal("read the working directory for bad args")
		return "", nil
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"new"}, "backlog new needs one quoted title"},
		{[]string{"new", "a", "b"}, "backlog new needs one quoted title"},
		{[]string{"new", "--help"}, "backlog new needs one quoted title"},
		{[]string{"new", "-h"}, "backlog new needs one quoted title"},
		{[]string{"4000", "4001"}, "backlog takes nothing but new and a quoted title"},
		{[]string{"wat"}, `backlog has no command "wat", only new`},
	} {
		err := presentation.Commands{}.Run(c.args, cwd, io.Discard)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Run(%q) = %v, want %q", c.args, err, c.want)
		}
	}
}

func TestNewPrintsTheItemsFileOrWhyThereIsNone(t *testing.T) {
	root := t.TempDir()
	items := filepath.Join(root, ".backlog", "items")
	if err := os.MkdirAll(items, 0o755); err != nil {
		t.Fatal(err)
	}
	commands := presentation.Commands{FindBacklog: workspace{root}, CreateItem: func(dir string) presentation.CreateItem {
		return usecases.NewCreateItemUseCase(data.Store{Dir: dir})
	}}
	run := func(title string) (string, error) {
		var out strings.Builder
		err := commands.Run([]string{"new", title}, func() (string, error) { return root, nil }, &out)
		return out.String(), err
	}
	if out, err := run("Fix the thing"); err != nil || out != filepath.Join(items, "001-fix-the-thing.md")+"\n" {
		t.Errorf("new said %q, %v", out, err)
	}
	if out, err := run(" "); err == nil || err.Error() != "title required" || out != "" {
		t.Errorf("new without a title said %q, %v", out, err)
	}
}
