package qbs

import (
	"os/exec"
	"strings"
	"testing"
)

// TestSharedContextIsUntracked guards the shared, Git-ignored context dirs:
// they live in the primary checkout and never in version control.
func TestSharedContextIsUntracked(t *testing.T) {
	out, err := exec.Command("git", "ls-files", "--", ".specs", ".research", ".backlog", ".artifacts").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	if tracked := strings.TrimSpace(string(out)); tracked != "" {
		t.Errorf("shared context is tracked; run git rm -r --cached on:\n%s", tracked)
	}
}
