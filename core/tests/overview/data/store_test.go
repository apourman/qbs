package data_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	notesfiles "github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/usecases"
	"github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/domain"
)

// findNotes finds notes only beside a project's code.
func findNotes(t *testing.T) overview.FindNotes {
	return notes.NewFindNotesUseCase(notesfiles.Disk{Home: t.TempDir(), NotesFolders: func() ([]string, error) { return nil, nil }})
}

// A project from someone else can hold a link, which Git keeps like any file.
func TestAFolderAroundTheProjectHoldsNoneOfItsNotes(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repos := filepath.Join(home, "repos")
	for _, dir := range []string{"repos/one/.git", "vault/one/specs"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for to, isOne := range map[string]bool{
		"../../vault/one/specs":                      true,
		filepath.Join(home, "vault", "one", "specs"): true,
		".": false, "..": false, "../..": false, "/": false,
		// WSL shows its whole disk a second time, there.
		"/mnt": false, "/mnt/wslg": false, "/mnt/wslg/distro": false, "/mnt/wslg/distro" + repos: false,
	} {
		link := filepath.Join(repos, "one", ".specs")
		_ = os.Remove(link)
		if err := os.Symlink(to, link); err != nil {
			t.Skip("no symbolic links here: ", err)
		}
		projects, err := data.Store{Folder: repos, FindNotes: findNotes(t)}.Projects()
		if err != nil {
			t.Fatal(err)
		}
		if got := len(projects) == 1; got != isOne {
			t.Errorf("a link to %s counts as the project's notes: %v, want %v", to, got, isOne)
		}
	}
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

func TestAHiddenProjectIsFoundOnlyByItsExactName(t *testing.T) {
	home := t.TempDir()
	repos := filepath.Join(home, "repos")
	for _, dir := range []string{"repos/.dots/.backlog", "repos/one/.backlog", "repos/.empty", "repos/.around", ".backlog", "outside/.backlog"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("..", filepath.Join(repos, ".around", ".backlog")); err != nil {
		t.Skip("no symbolic links here: ", err)
	}
	store := data.Store{Folder: repos, FindNotes: findNotes(t)}
	for _, name := range []string{".dots", "one"} {
		if project, err := store.Project(name); err != nil || project.Folders["backlog"] != filepath.Join(repos, name, ".backlog") {
			t.Errorf("Project(%q) = %v, %v", name, project, err)
		}
	}
	for _, name := range []string{"", ".", "..", "../outside", "./one", "one/", "one/../.dots", ".empty", ".around", ".DOTS", "nothing"} {
		if project, err := store.Project(name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Project(%q) = %v, %v, want none", name, project, err)
		}
	}
	projects, err := store.Projects()
	if err != nil || len(projects) != 1 || projects[0].Name != "one" {
		t.Errorf("Projects() = %v, %v, want only one", projects, err)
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
	store := data.Store{Folder: repos, FindNotes: findNotes(t)}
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
