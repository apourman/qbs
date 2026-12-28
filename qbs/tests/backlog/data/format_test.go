package data_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/qbs/backlog/data"
)

// A header line named like a key qbs derives is not that key: the item keeps
// its own text, and a save keeps it too.
func TestHeaderLinesDoNotReplaceWhatQbsDerives(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "001-x.md")
	write(t, path, "---\ntitle: X\nbody: header\nid: 9\nversion: 9\nwaits-on: 9\nowner: sam\n---\n\nThe real text.\n")
	store := data.Store{Dir: dir}
	item, err := store.Get("001-x")
	if err != nil {
		t.Fatal(err)
	}
	if item["body"] != "The real text." || item["id"] != "001-x" || item["version"] == "9" || item["waits-on"] != "" {
		t.Errorf("read %v", item)
	}

	item["status"] = "done"
	if _, err := store.Put(item); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"status: done\n", "owner: sam\n", "---\n\nThe real text.\n"} {
		if !strings.Contains(string(saved), want) {
			t.Errorf("saved without %q:\n%s", want, saved)
		}
	}
	for _, key := range []string{"body:", "id:", "version:", "waits-on:"} {
		if strings.Contains(string(saved), key) {
			t.Errorf("saved with %s\n%s", key, saved)
		}
	}
}
