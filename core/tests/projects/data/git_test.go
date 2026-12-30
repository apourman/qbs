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

func TestAuthorIsWhatANewProjectInTheFolderGets(t *testing.T) {
	home := t.TempDir()
	folder, err := filepath.EvalSymlinks(t.TempDir()) // Git compares the folder's long name
	if err != nil {
		t.Fatal(err)
	}
	machine.Home(t, home)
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
	if got, err := (data.Git{}).FolderAuthor(folder); err != nil || got != want {
		t.Errorf("set for the folder: %+v, %v", got, err)
	}
	// A setting for the folder counts as one even where it repeats the user's own.
	write(".gitconfig", "[user]\n\tname = Sam\n[includeIf \"gitdir:"+filepath.ToSlash(folder)+"/\"]\n\tpath = work\n")
	if got, err := (data.Git{}).FolderAuthor(folder); err != nil || got != want {
		t.Errorf("a name set twice: %+v, %v", got, err)
	}
	// What is saved is the user's own, so it is none of the folder's.
	write(".gitconfig", "")
	if err := (data.Git{}).SetAuthor(projects.Author{Email: "other@example.com"}); err != nil {
		t.Fatal(err)
	}
	if got, err := (data.Git{}).Author(folder); err != nil || got != (projects.Author{Email: "other@example.com"}) {
		t.Errorf("after saving an email alone: %+v, %v", got, err)
	}
	if got, err := (data.Git{}).FolderAuthor(folder); err != nil || got != (projects.Author{}) {
		t.Errorf("the user's own: %+v, %v", got, err)
	}
}
