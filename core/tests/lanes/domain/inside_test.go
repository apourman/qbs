package domain_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/lanes/domain"
)

func TestWhatGitTakesForARepository(t *testing.T) {
	for name, want := range map[string]bool{
		".git": true, ".GIT": true, ".git.": true, ".git ": true, ".g\u200dit": true, "GIT~1": true, "HEAD": true, "head": true,
		".gitignore": false, ".github": false, "git": false, "head.md": false, "digit.md": false, "spec.md": false,
	} {
		if got := domain.Repository(name); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
}

func TestTheSkillsThatDoNotFitAreListed(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	guide, err := os.ReadFile(filepath.Join(root, "docs", "workers.md"))
	if err != nil {
		t.Fatal(err)
	}
	for name, why := range domain.Unfit {
		if _, err := os.Stat(filepath.Join(root, ".agents", "skills", name, "SKILL.md")); err != nil {
			t.Errorf("no packaged skill is called %s", name)
		}
		if !strings.Contains(string(guide), "| `"+name+"` | "+why+" |") {
			t.Errorf("docs/workers.md does not say why %s does not fit", name)
		}
	}
}
