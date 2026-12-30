package data_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/core/projects/data"
	projects "github.com/apourman/qbs/core/projects/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

type settings struct{ projects.SettingsStore }

func (s settings) Settings() (projects.Settings, error) {
	return projects.Settings{Notes: filepath.Join(os.Getenv("HOME"), "notes")}, nil
}

// Inside a Git hook or alias, GIT_DIR names the repository qbs was started from.
func TestAProjectIsMadeInItsOwnFolderWithGitDirSet(t *testing.T) {
	home, folder, other := t.TempDir(), t.TempDir(), t.TempDir()
	machine.Home(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(args ...string) string {
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	git("config", "--global", "user.name", "Sam")
	git("config", "--global", "user.email", "sam@example.com")
	git("init", "-q", "-b", "main", other)
	git("-C", other, "commit", "-q", "--allow-empty", "-m", "theirs")
	git("-C", other, "config", "user.name", "Other")
	before := git("-C", other, "rev-parse", "HEAD")
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))

	want := projects.Author{Name: "Sam", Email: "sam@example.com"}
	if got, err := (data.Git{}).Author(folder); err != nil || got != want {
		t.Errorf("author: %+v, %v", got, err)
	}
	dir, err := (data.Disk{Folder: folder, Settings: settings{}}).MakeCode("new", "New", "A project.")
	if err != nil {
		t.Fatal(err)
	}
	head, err := (data.Checkout{}).Head(dir)
	os.Unsetenv("GIT_DIR")
	if err != nil || head+"\n" != git("-C", dir, "rev-parse", "HEAD") {
		t.Errorf("head of the new project: %q, %v", head, err)
	}
	if after := git("-C", other, "rev-parse", "HEAD"); after != before {
		t.Errorf("the other repository got a commit: %s", after)
	}
}
