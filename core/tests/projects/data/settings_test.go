package data_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	projectfiles "github.com/apourman/qbs/core/projects/data"
)

func TestSettingsSayWhereAReportOfASaveMayBe(t *testing.T) {
	home := t.TempDir()
	own, vault := filepath.Join(home, "qbs-notes"), filepath.Join(home, "vault")
	store := projectfiles.Settings{Home: home}
	chosen, err := store.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(chosen.WithNotes(rooted("/moved"))); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(chosen.WithNotes(rooted("/first")).WithNotes(rooted("/second"))); err != nil {
		t.Fatal(err)
	}
	current, others := store.NotesFolders()
	if current != rooted("/second") || !slices.Equal(others, []string{own, rooted("/first"), vault, own}) {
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

// rooted is path, written with slashes from the root, as a whole path of this system:
// Windows wants a drive before it, and \ between its names.
func rooted(path string) string {
	return filepath.FromSlash(filepath.VolumeName(os.TempDir()) + path)
}
