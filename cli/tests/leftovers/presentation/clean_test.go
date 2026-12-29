package presentation_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/leftovers/presentation"
	leftovers "github.com/apourman/qbs/core/leftovers/usecases"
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

type oddLeft struct{}

func (oddLeft) Execute(leftovers.CleanLeftoversInput) ([]leftovers.Leftover, error) {
	return []leftovers.Leftover{
		{Path: "/w/a\x1b[2J\nb", Kept: "uncommitted or untracked file: c\r\nd"},
		{Path: "/w/e", Err: errors.New("could not remove f\ng")},
	}, nil
}

func TestCleanKeepsEachFolderToOneLine(t *testing.T) {
	clean := presentation.Commands{CleanLeftovers: func(string) (presentation.CleanLeftovers, error) { return oddLeft{}, nil }}
	var out bytes.Buffer
	if err := clean.Clean(nil, func() (string, error) { return "", nil }, &out); err == nil {
		t.Fatal("a folder that could not be removed is no error")
	}
	for _, want := range []string{"/w/a?[2J?b (uncommitted or untracked file: c??d)\n", "/w/e (could not remove f?g)\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("clean prints %q, without %q", out.String(), want)
		}
	}
}
