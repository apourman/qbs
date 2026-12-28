package data_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/qbs/projects/data"
	projects "github.com/apourman/qbs/qbs/projects/domain"
)

func TestAuthorIsWhatANewProjectInTheFolderGets(t *testing.T) {
	home, folder := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(home, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitconfig", "[includeIf \"gitdir:"+filepath.ToSlash(folder)+"/\"]\n\tpath = work\n")
	write("work", "[user]\n\tname = Sam\n\temail = sam@example.com\n")
	want := projects.Author{Name: "Sam", Email: "sam@example.com"}

	if got, err := (data.Git{}).Author(folder); err != nil || got != want {
		t.Errorf("in the folder: %+v, %v", got, err)
	}
	if left, err := os.ReadDir(folder); err != nil || len(left) != 0 {
		t.Errorf("left in the folder: %v, %v", left, err)
	}
	// Even a qbs started in a repository there reads none of the folder's settings as
	// the user's own.
	project := filepath.Join(folder, "started-here")
	if out, err := exec.Command("git", "init", "-q", project).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Chdir(project)
	if got, err := (data.Git{}).Author(""); err != nil || got != (projects.Author{}) {
		t.Errorf("outside any repository: %+v, %v", got, err)
	}
	if err := (data.Git{}).SetAuthor(projects.Author{Email: "other@example.com"}); err != nil {
		t.Fatal(err)
	}
	if got, err := (data.Git{}).Author(""); err != nil || got != (projects.Author{Email: "other@example.com"}) {
		t.Errorf("after saving an email alone: %+v, %v", got, err)
	}
}
