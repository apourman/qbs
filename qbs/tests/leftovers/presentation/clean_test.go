package presentation_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/apourman/qbs/qbs/leftovers/presentation"
	leftovers "github.com/apourman/qbs/qbs/leftovers/usecases"
)

type nothingLeft struct{}

func (nothingLeft) Execute(leftovers.CleanLeftoversInput) ([]leftovers.Leftover, error) {
	return nil, nil
}

func TestCleanEndsWithTheWSLNoteOnlyAfterRemovingInWSL(t *testing.T) {
	for _, c := range []struct {
		args []string
		wsl  bool
		want bool
	}{
		{[]string{"--apply"}, true, true},
		{[]string{"--apply"}, false, false},
		{nil, true, false},
	} {
		clean := presentation.Commands{
			CleanLeftovers: func(string) (presentation.CleanLeftovers, error) { return nothingLeft{}, nil },
			WSL:            c.wsl,
		}
		var out bytes.Buffer
		if err := clean.Clean(c.args, func() (string, error) { return "", nil }, &out); err != nil {
			t.Fatal(err)
		}
		if got := strings.HasSuffix(out.String(), "only after the WSL disk is compacted.\n"); got != c.want {
			t.Errorf("clean %v in WSL %v ends:\n%s", c.args, c.wsl, out.String())
		}
	}
}
