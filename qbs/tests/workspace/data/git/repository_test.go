package git_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/qbs/workspace/data/git"
)

func TestTheRepositoryIsTheFoldersWithGitDirSet(t *testing.T) {
	mine, other := t.TempDir(), t.TempDir()
	for _, dir := range []string{mine, other} {
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(mine, "context.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", mine, "add", "context.md").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))

	repo, err := git.CLI{}.Detect(mine)
	if want, _ := filepath.EvalSymlinks(mine); err != nil || repo.CommonDir != filepath.Join(mine, ".git") || repo.Root != want {
		t.Errorf("detected %+v, %v", repo, err)
	}
	if tracked, err := (git.CLI{}).Tracked(mine, "context.md"); err != nil || len(tracked) != 1 {
		t.Errorf("tracked %v, %v", tracked, err)
	}
}
