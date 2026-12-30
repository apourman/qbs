// Package tests holds the core's tests that span features.
package tests

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	notesfiles "github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/usecases"
	"github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/domain"
)

// findNotes finds notes beside a project's code and in the folders of notes.
func findNotes(t *testing.T, folders ...string) overview.FindNotes {
	return notes.NewFindNotesUseCase(notesfiles.Disk{Home: t.TempDir(), NotesFolders: func() ([]string, error) { return folders, nil }})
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

func TestAFolderWithOnlyACardAndClaudesMemoriesMakesNoProject(t *testing.T) {
	repos, home, vault := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{filepath.Join(repos, "one", ".git"), filepath.Join(vault, "one", "memory")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(vault, "one", "project.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	store := data.Store{Folder: repos, Removed: home, FindNotes: findNotes(t, vault)}
	if projects, err := store.Projects(); err != nil || len(projects) != 0 {
		t.Errorf("Projects() = %v, %v, want none", projects, err)
	}
	if err := os.Mkdir(filepath.Join(vault, "one", "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if projects, err := store.Projects(); err != nil || len(projects) != 1 {
		t.Errorf("with specs: Projects() = %v, %v, want one", projects, err)
	}
}
