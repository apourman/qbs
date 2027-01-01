package data_test

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	projectfiles "github.com/apourman/qbs/core/projects/data"
	projects "github.com/apourman/qbs/core/projects/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestSettingsSayWhereAReportOfASaveMayBe(t *testing.T) {
	home := t.TempDir()
	own, vault := filepath.Join(home, "qbs-notes"), filepath.Join(home, "vault")
	store := projectfiles.Settings{Home: home}
	chosen, err := store.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(chosen.WithNotes(machine.Rooted("/moved"))); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(chosen.WithNotes(machine.Rooted("/first")).WithNotes(machine.Rooted("/second"))); err != nil {
		t.Fatal(err)
	}
	current, others := store.NotesFolders()
	if current != machine.Rooted("/second") || !slices.Equal(others, []string{own, machine.Rooted("/first"), vault, own}) {
		t.Errorf("got %q and %q", current, others)
	}

	if err := os.WriteFile(filepath.Join(home, ".config", "qbs", "settings.json"), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The usual folders are still looked in when the choices cannot be read.
	if current, others := store.NotesFolders(); current != "" || !slices.Equal(others, []string{vault, own}) {
		t.Errorf("unreadable choices: %q and %q", current, others)
	}
}

// A choice that was saved and cannot be read back would leave qbs without any.
func TestSettingsKeepEveryChoiceOfSetup(t *testing.T) {
	store := projectfiles.Settings{Home: t.TempDir()}
	for _, code := range []projects.CodeHome{projects.OnGitHub, projects.OnServer, projects.WithQbs, projects.OnlyHere} {
		if err := store.Save(projects.Settings{Code: code}); err != nil {
			t.Fatal(err)
		}
		if got, err := store.Settings(); err != nil || got.Code != code {
			t.Errorf("%s: %q, %v", code, got.Code, err)
		}
	}
}

func TestAChoiceIsSavedWhileThePageReadsTheOnesBefore(t *testing.T) {
	store := projectfiles.Settings{Home: t.TempDir()}
	before := projects.Settings{Code: projects.OnlyHere, Notes: t.TempDir()}
	if err := store.Save(before); err != nil {
		t.Fatal(err)
	}
	// Windows refuses to replace a file that somebody reads, and to read one that is replaced.
	var reader sync.WaitGroup
	saved := make(chan struct{})
	reader.Go(func() {
		for {
			if _, err := store.Settings(); err != nil {
				t.Error("reading:", err)
			}
			select {
			case <-saved:
				return
			default:
			}
		}
	})
	for range 200 {
		if err := store.Save(before); err != nil {
			t.Error("saving:", err)
			break
		}
	}
	close(saved)
	reader.Wait()
}
