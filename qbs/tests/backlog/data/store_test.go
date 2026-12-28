package data_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/qbs/backlog/data"
)

// sized makes a file of size bytes that takes up no room.
func sized(t *testing.T, path string, size int64) {
	t.Helper()
	write(t, path, "")
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
}

func TestAnItemTooLargeToReadLeavesTheOthers(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "001-a.md"), "---\ntitle: A\n---\n")
	sized(t, filepath.Join(dir, "002-large.md"), 5<<20)
	write(t, filepath.Join(dir, "003-c.md"), "---\ntitle: C\n---\n")
	store := data.Store{Dir: dir}
	items, err := store.List()
	if len(items) != 2 || items[0]["title"] != "A" || items[1]["title"] != "C" {
		t.Errorf("List() = %.300v, want the first and the last", items)
	}
	if err == nil || !strings.Contains(err.Error(), "002-large.md is larger than 4 MB") {
		t.Errorf("List() says %v, want the item it left out", err)
	}
	if _, err := store.Get("002-large"); err == nil {
		t.Error("Get() reads the item that is too large")
	}
}

func TestItemsAreReadUntilTheyComeToTooMuch(t *testing.T) {
	dir := t.TempDir()
	for i := range 20 {
		sized(t, filepath.Join(dir, fmt.Sprintf("%03d-a.md", i+1)), 4<<20)
	}
	items, err := data.Store{Dir: dir}.List()
	if len(items) != 16 {
		t.Errorf("List() holds %d items of 4 MB, want 16", len(items))
	}
	if err == nil || strings.Count(err.Error(), "64 MB") != 1 || !strings.Contains(err.Error(), "017-a.md") {
		t.Errorf("List() says %v, want once where it stopped", err)
	}
}
