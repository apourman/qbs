package presentation_test

import (
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/workspace/presentation"
)

type oddWorkspace struct{}

func (oddWorkspace) Execute(string) (string, []string, error) {
	return "/w/a\x1b[2J\nb", []string{"preserving existing local file c\nd\x07"}, nil
}

func TestInitKeepsEachWarningToOneLine(t *testing.T) {
	var out, errs strings.Builder
	if err := presentation.Init(oddWorkspace{}, "", &out, &errs); err != nil {
		t.Fatal(err)
	}
	if want := "warning: preserving existing local file c?d?\n"; errs.String() != want {
		t.Errorf("init warns %q, want %q", errs.String(), want)
	}
	if want := "Initialized Git worktree: /w/a?[2J?b\n"; out.String() != want {
		t.Errorf("init prints %q, want %q", out.String(), want)
	}
}
