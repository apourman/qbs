package data_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
)

func TestSavingNotesReadsEveryFolderOnce(t *testing.T) {
	root := t.TempDir()
	report := func(folder, content string) string {
		dir := filepath.Join(root, folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if content != "" {
			if err := os.WriteFile(filepath.Join(dir, "Saving status.md"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	now := report("now", "# Saving status\n\n**No problems.**\n")
	before := report("before", "**Needs attention.** The disk is full.\n\n- Last\n")
	silent := report("silent", "")
	other := report("other", "Nothing this automatic save would write.\n")
	linked := filepath.Join(root, "linked")
	if err := os.Symlink(before, linked); err != nil {
		t.Skip("no symbolic links here: ", err)
	}
	old := time.Now().Add(-9 * 24 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(filepath.Join(before, "Saving status.md"), old, old); err != nil {
		t.Fatal(err)
	}

	got := overviewfiles.SavingNotes(func() (string, []string) {
		return now, []string{before, linked, before, silent, other, filepath.Join(root, "gone"), "", "relative"}
	}).Saved()
	if len(got) != 2 || got[0].Folder != now || !got[0].Current || got[0].Problem != "" ||
		got[1].Folder != before || got[1].Current || got[1].Problem != "The disk is full." || !got[1].At.Equal(old) {
		t.Errorf("got %+v", got)
	}
	// The folder new projects go to is unknown when the choices cannot be read.
	got = overviewfiles.SavingNotes(func() (string, []string) { return "", []string{before} }).Saved()
	if len(got) != 1 || got[0].Current {
		t.Errorf("without a current folder: %+v", got)
	}
}
