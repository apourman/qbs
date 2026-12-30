package data_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/core/notes/data"
)

func TestHomesReadsTheFolderOfCodeOffTheCard(t *testing.T) {
	home, notes := t.TempDir(), t.TempDir()
	elsewhere := filepath.Join(t.TempDir(), "x")
	disk := data.Disk{Home: home, NotesFolders: func() ([]string, error) { return []string{filepath.Join(notes, "none"), notes}, nil }}
	card := filepath.Join(notes, "x", "project.md")
	if err := os.Mkdir(filepath.Dir(card), 0o755); err != nil {
		t.Fatal(err)
	}
	if homes, err := disk.Homes("x"); err != nil || len(homes) != 0 {
		t.Errorf("a folder without a card: %v, %v", homes, err)
	}
	for text, want := range map[string]string{
		"---\nname: \"X\"\ncode: \"~/repos/x\"\nsave-online: true\n---\n": filepath.Join(home, "repos", "x"),
		"---\r\ncode: ~/repos/x \r\n---\r\n":                              filepath.Join(home, "repos", "x"),
		fmt.Sprintf("---\ncode: %q\n---\n", elsewhere):                    elsewhere,
		"---\ncode: '~/repos/x'\n---\n":                                   filepath.Join(home, "repos", "x"),
		"---\ncode: ~/repos/x # it's here\n---\n":                         filepath.Join(home, "repos", "x"),
		"---\ncode: \"~/repos/x\" # here\n---\n":                          filepath.Join(home, "repos", "x"),
		"---\ncode: # not yet\n---\n":                                     "",
		"# X\n":                                                           "",
	} {
		if err := os.WriteFile(card, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		homes, err := disk.Homes("x")
		if err != nil || len(homes) != 1 || homes[0].Dir != filepath.Dir(card) || homes[0].Code != want {
			t.Errorf("%q: %v, %v, want code in %q", text, homes, err, want)
		}
	}
}
