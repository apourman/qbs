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

// Some Windows editors end lines with CRLF, and Notepad can start a file with a
// byte order mark. Such an item reads like any other, and a save leaves it one
// header and all its text.
func TestAnItemFromAWindowsEditorReadsAndSavesLikeAnyOther(t *testing.T) {
	const lf = "---\ntitle: X\nstatus: open\nowner: sam\n---\n\nFirst.\n\nSecond.\n"
	const want = "---\ntitle: X\nkind: \narea: \nstatus: done\nsource: \ncreated: \nowner: sam\n---\n\nFirst.\n\nSecond.\n"
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	for name, text := range map[string]string{
		"CRLF":                     crlf,
		"mixed line endings":       "---\r\ntitle: X\nstatus: open\r\nowner: sam\r\n---\n\r\nFirst.\r\n\nSecond.\r\n",
		"byte order mark":          "\ufeff" + lf,
		"byte order mark and CRLF": "\ufeff" + crlf,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "001-x.md")
			store := data.Store{Dir: dir}
			write(t, path, lf)
			plain, err := store.Get("001-x")
			if err != nil {
				t.Fatal(err)
			}
			write(t, path, text)
			item, err := store.Get("001-x")
			if err != nil {
				t.Fatal(err)
			}
			if item["title"] != "X" || item["status"] != "open" || item["owner"] != "sam" || item["body"] != "First.\n\nSecond." {
				t.Errorf("read %q", item)
			}
			// The version is of the bytes on disk, so a copy of other bytes is stale.
			if item["version"] == plain["version"] {
				t.Errorf("version %s is that of another file", item["version"])
			}

			item["status"] = "done"
			if _, err := store.Put(item); err != nil {
				t.Fatal(err)
			}
			saved, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(saved) != want {
				t.Errorf("saved %q, want %q", saved, want)
			}
		})
	}
}
