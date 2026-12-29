package usecases_test

import (
	"slices"
	"strings"
	"testing"

	app "github.com/apourman/qbs/core/workspace/usecases"
)

func TestSyncInstructionsKeepsTheUsersTextAroundItsBlock(t *testing.T) {
	const block = "<!-- qbs:begin -->\ntemplate instructions.md\n<!-- qbs:end -->\n"
	for name, c := range map[string]struct{ before, after string }{
		"no file":       {"", block},
		"the user's":    {"mine\n\n\n", "mine\n\n" + block},
		"an old block":  {"a\n<!-- qbs:begin -->\nold\n<!-- qbs:end -->\nb\n", "a\n" + block + "b\n"},
		"already there": {block, block},
	} {
		contents := map[string]string{"/home/rules.md": "old\n"}
		if c.before != "" {
			contents["/home/AGENTS.md"] = c.before
		}
		files := newDisk(contents)

		syncInstructions := app.NewSyncInstructionsUseCase(templates{}, instructionFiles{}, files)

		paths, err := syncInstructions.Execute()

		if err != nil || !slices.Equal(paths, []string{"/home/rules.md", "/home/AGENTS.md"}) {
			t.Fatalf("%s: got %q, %v", name, paths, err)
		}
		if got := files.text("/home/AGENTS.md"); got != c.after {
			t.Errorf("%s: AGENTS.md = %q, want %q", name, got, c.after)
		}
		if got := files.text("/home/rules.md"); got != "template instructions.md\n" {
			t.Errorf("%s: rules = %q", name, got)
		}
	}
}

func TestSyncInstructionsRefusesHalfABlock(t *testing.T) {
	const half = "<!-- qbs:begin -->\nmine\n"
	files := newDisk(map[string]string{"/home/AGENTS.md": half})

	syncInstructions := app.NewSyncInstructionsUseCase(templates{}, instructionFiles{}, files)

	_, err := syncInstructions.Execute()

	if err == nil || !strings.Contains(err.Error(), "incomplete QBS block") {
		t.Errorf("err = %v", err)
	}
	if got := files.text("/home/AGENTS.md"); got != half {
		t.Errorf("AGENTS.md = %q", got)
	}
}
