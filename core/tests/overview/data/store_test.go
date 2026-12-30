package data_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// dotted finds the note folders that start with a dot, standing in for the notes feature.
type dotted struct{}

func (dotted) Execute(project string) (shared.Notes, error) {
	found := shared.Notes{Dir: project, Folders: map[string]shared.NoteFolder{}}
	for _, name := range shared.NoteFolders {
		path := filepath.Join(project, "."+name)
		_, err := os.Stat(path)
		found.Folders[name] = shared.NoteFolder{Path: path, There: err == nil}
	}
	return found, nil
}

func TestAProjectsRemotesAreItsOwnWithGitDirSet(t *testing.T) {
	mine, other := t.TempDir(), t.TempDir()
	for dir, remote := range map[string]string{mine: "https://example.com/mine.git", other: "https://example.com/other.git"} {
		for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", remote}} {
			if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		}
	}
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))

	got := (data.Store{}).Profile(overview.Project{Dir: mine}).Remotes
	if len(got) != 1 || got[0] != "https://example.com/mine.git" {
		t.Errorf("remotes: %v", got)
	}
}

func TestNotesTooLargeToReadAreNamedAndLeftOut(t *testing.T) {
	repos := t.TempDir()
	// sized makes a note of size bytes that takes up no room.
	sized := func(name string, size int64) {
		t.Helper()
		path := filepath.Join(repos, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
	}
	sized("one/.research/large.md", 5<<20)
	sized("one/.research/small.md", 10)
	sized("one/.artifacts/large.html", 5<<20) // only its start is read
	for i := range 20 {
		sized(fmt.Sprintf("many/.specs/%02d/spec.md", i+1), 4<<20)
	}
	sized("many/.research/after.md", 10)
	store := data.Store{Folder: repos, FindNotes: dotted{}}
	for name, want := range map[string]struct {
		notes int
		says  string
	}{
		"one":  {2, "research/large.md is larger than 4 MB"},
		"many": {16, "specs/17/spec.md"},
	} {
		project, err := store.Project(name)
		if err != nil {
			t.Fatal(err)
		}
		notes, err := store.Notes(project)
		if len(notes) != want.notes || err == nil || !strings.Contains(err.Error(), want.says) || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: %d notes and %v, want %d and only %q", name, len(notes), err, want.notes, want.says)
		}
	}
	one, _ := store.Project("one")
	if _, err := store.Note(one, "research/large.md"); err == nil {
		t.Error("Note() reads the note that is too large")
	}
}

func TestReleasesAreTheTagsOfTheProjectItself(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"app/a.txt": "a", "app/inside/b.txt": "b"})
	code := filepath.Join(folder, "app")
	git := func(at string, args ...string) {
		t.Setenv("GIT_COMMITTER_DATE", at)
		machine.Git(t, code, append([]string{"-c", "user.name=Sam", "-c", "user.email=sam@example.com"}, args...)...)
	}
	git("2026-12-01T10:00:00Z", "init", "-q")
	git("2026-12-01T10:00:00Z", "add", "-A")
	git("2026-12-01T10:00:00Z", "commit", "-qm", "Not what went out")
	git("2026-12-01T10:00:00Z", "tag", "v1")
	git("2026-12-05T10:00:00Z", "tag", "-a", "v2", "-m", "Cranes")
	got, err := data.Tags{}.Releases(overview.Project{Name: "app", Dir: code})
	if err != nil || len(got) != 2 || got[0].Name != "v2" || got[0].About != "Cranes" || got[0].At.UTC().Day() != 5 || got[1].Name != "v1" || got[1].About != "" {
		t.Errorf("released %+v, %v", got, err)
	}
	if inside, err := (data.Tags{}).Releases(overview.Project{Dir: filepath.Join(code, "inside")}); err != nil || len(inside) != 0 {
		t.Errorf("a folder without a repository of its own has %+v, %v", inside, err)
	}
}
