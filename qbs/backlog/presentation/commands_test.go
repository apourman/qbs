package presentation_test

import (
	"io"
	"strings"
	"testing"

	"github.com/apourman/qbs/qbs/backlog/presentation"
)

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
