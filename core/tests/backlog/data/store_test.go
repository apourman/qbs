package data_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/backlog/data"
	backlog "github.com/apourman/qbs/core/backlog/domain"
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

func TestAddPassesOverANumberTooLargeToCountOnFrom(t *testing.T) {
	s := data.Store{Dir: t.TempDir()}
	for _, name := range []string{"007-a.md", "9223372036854775807-b.md", "99999999999999999999-c.md", "-d.md"} {
		write(t, filepath.Join(s.Dir, name), "---\ntitle: X\nstatus: open\n---\n")
	}
	if item, err := s.Add(backlog.Item{"title": "New"}); err != nil || item["id"] != "008-new" {
		t.Errorf("Add() = %q, %v, want 008-new", item["id"], err)
	}
}

func TestAddGivesUpOnAFolderThatRefusesEveryClaim(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a folder that its owner may not write in is for others than root, and not on Windows")
	}
	s := data.Store{Dir: t.TempDir()}
	if err := os.Chmod(s.Dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(s.Dir, 0o755) })
	if _, err := s.Add(backlog.Item{"title": "New"}); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Add() = %v, want that it may not", err)
	}
}

func TestConcurrentAddsGetDistinctNumbers(t *testing.T) {
	s := data.Store{Dir: t.TempDir()}
	const n = 20
	ids := make(chan string, n)
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			item, err := s.Add(backlog.Item{"title": "Same title"})
			ids <- item["id"]
			errs <- err
		}()
	}
	seen := map[string]bool{}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
		num, _, _ := strings.Cut(<-ids, "-")
		if seen[num] {
			t.Fatalf("number %s used twice", num)
		}
		seen[num] = true
	}
	if matches, _ := filepath.Glob(filepath.Join(s.Dir, ".*")); len(matches) != 0 {
		t.Errorf("claims left behind: %v", matches)
	}
}
