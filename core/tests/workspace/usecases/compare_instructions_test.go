package usecases_test

import (
	"testing"

	app "github.com/apourman/qbs/core/workspace/usecases"
)

func TestCompareInstructions(t *testing.T) {
	const rules, block = "template instructions.md\n", "<!-- qbs:begin -->\ntemplate instructions.md\n<!-- qbs:end -->\n"
	for name, c := range map[string]struct {
		rules, shared     string // "" for no file
		installed, behind bool
	}{
		"as installed":         {rules, "mine\n\n" + block + "mine\n", true, false},
		"older rules":          {"old\n", block, true, true},
		"no rules":             {"", block, true, true},
		"an older block":       {rules, "<!-- qbs:begin -->\nold\n<!-- qbs:end -->\n", true, true},
		"no block":             {rules, "mine\n", true, true},
		"half a block":         {rules, "<!-- qbs:begin -->\nold\n", true, true},
		"never installed":      {"", "", false, false},
		"only the user's text": {"", "mine\n", false, false},
	} {
		contents := map[string]string{}
		for path, text := range map[string]string{"/home/rules.md": c.rules, "/home/AGENTS.md": c.shared} {
			if text != "" {
				contents[path] = text
			}
		}
		got, err := app.NewCompareInstructionsUseCase(templates{}, instructionFiles{}, newDisk(contents)).Execute()
		if err != nil || got.Installed != c.installed || got.Behind != c.behind {
			t.Errorf("%s: got %+v, %v, want installed %v, behind %v", name, got, err, c.installed, c.behind)
		}
	}
}
