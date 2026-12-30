package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	notesfiles "github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/usecases"
	making "github.com/apourman/qbs/core/projects/data"
	projects "github.com/apourman/qbs/core/projects/domain"
)

type notesIn struct {
	projects.SettingsStore
	folder string
}

func (n notesIn) Settings() (projects.Settings, error) {
	return projects.Settings{Notes: n.folder}, nil
}

// Windows refuses to make links without an administrator.
func TestANewProjectsNotesAreInTheNotesFolderAndNothingIsBesideItsCode(t *testing.T) {
	home := t.TempDir()
	repos, vault, config := filepath.Join(home, "repos"), filepath.Join(home, "vault"), filepath.Join(home, ".gitconfig")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // the same on Windows
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if err := os.WriteFile(config, []byte("[user]\n\tname = Sam\n\temail = sam@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(repos, 0o755); err != nil {
		t.Fatal(err)
	}
	disk := making.Disk{Folder: repos, Settings: notesIn{folder: vault}}
	if _, err := disk.MakeHome(projects.Card{Slug: "box", Name: "Box"}); err != nil {
		t.Fatal(err)
	}
	code, err := disk.MakeCode("box", "Box", "A box.")
	if err != nil {
		t.Fatal(err)
	}
	made, err := os.ReadDir(code)
	if err != nil || len(made) != 2 || made[0].Name() != ".git" || made[1].Name() != "README.md" {
		t.Errorf("the code folder holds %v, %v", made, err)
	}

	if err := os.MkdirAll(filepath.Join(code, ".research", "one"), 0o755); err != nil { // a stray one
		t.Fatal(err)
	}
	found, err := notes.NewFindNotesUseCase(notesfiles.Disk{Home: home, NotesFolders: func() ([]string, error) { return []string{vault}, nil }}).Execute(code)
	if err != nil || !found.Apart || found.Dir != filepath.Join(vault, "box") {
		t.Errorf("notes in %q, apart %v, %v", found.Dir, found.Apart, err)
	}
	for _, kind := range []string{"backlog", "specs", "research", "artifacts"} {
		if folder := found.Folders[kind]; !folder.There || folder.Path != filepath.Join(vault, "box", kind) {
			t.Errorf("%s: %+v", kind, folder)
		}
	}

	// Run again, the project keeps its home, despite the stray file and another notes folder.
	if err := os.WriteFile(filepath.Join(code, ".research", "one", "stray.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, chosen := range []string{vault, filepath.Join(home, "notes")} {
		again := making.Disk{Folder: repos, Settings: notesIn{folder: chosen}}
		dir, err := again.MakeHome(projects.Card{Slug: "box", Name: "Box"})
		if err != nil || dir != filepath.Join(vault, "box") {
			t.Errorf("with notes in %s, run again: %q, %v", chosen, dir, err)
		}
		card, err := os.ReadFile(filepath.Join(vault, "box", "project.md"))
		if err != nil || !strings.Contains(string(card), "\nnotes: here\n") {
			t.Errorf("the card: %s, %v", card, err)
		}
	}

	if err := os.RemoveAll(code); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vault, "box", "specs", "spec.md"), nil, 0o644); err != nil {
		t.Errorf("the notes went with the code: %v", err)
	}
	if again, err := disk.Find("box"); err != nil || !again.Notes {
		t.Errorf("another project may take its notes: %+v, %v", again, err)
	}
	// The vault counts also for someone who keeps their notes elsewhere now.
	elsewhere := making.Disk{Folder: repos, Settings: notesIn{folder: filepath.Join(home, "notes")}}
	if again, err := elsewhere.Find("box"); err != nil || !again.Notes {
		t.Errorf("another project may take its notes in the vault: %+v, %v", again, err)
	}
}
