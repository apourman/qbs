package data_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestLooseNotesAreWhatNoProjectHolds(t *testing.T) {
	folder := machine.Projects(t, map[string]string{
		"idea.md": "one", "Loose notes/two.md": "two", "Ideas/deep/three.md": "three", "pic.png": "p",
		"Saving status.md": "s", ".obsidian/a.md": "a",
		"app/project.md": "card", "app/research/a.md": "a", "other/backlog/items/001-a.md": "i",
	})
	disk := data.Disk{NotesFolders: func() ([]string, error) { return []string{folder, t.TempDir()}, nil }}
	found, err := disk.Loose()
	slices.Sort(found.Paths)
	if want := []string{"Ideas/deep/three.md", "Loose notes/two.md", "idea.md"}; err != nil || found.Dir != folder || !slices.Equal(found.Paths, want) {
		t.Errorf("%+v %v", found, err)
	}
	slices.Sort(found.Left)
	if want := []string{".obsidian", "app", "other"}; !slices.Equal(found.Left, want) {
		t.Errorf("left out %v, want %v", found.Left, want)
	}

	files, err := disk.LooseFiles(&sync.Mutex{})
	if err != nil {
		t.Fatal(err)
	}
	if text, err := files.Read("loose/idea.md"); err != nil || string(text) != "one" {
		t.Errorf("%q %v", text, err)
	}
	// No path leads into a project's folder, however it is meant.
	if _, err := files.Read("loose/app/research/a.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	if err := files.Write("loose/app/new.md", []byte("x"), ""); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	if err := files.Move("loose/idea.md", "loose/app/research/b.md"); !errors.Is(err, notes.ErrInProject) {
		t.Error(err)
	}
	// A note's name cannot make a folder a project's, which would hide it.
	for _, to := range []string{"loose/Ideas/research/b.md", "loose/new/project.md"} {
		if err := files.Move("loose/idea.md", to); !errors.Is(err, notes.ErrInProject) {
			t.Error(to, err)
		}
	}
	if text, _ := os.ReadFile(filepath.Join(folder, "idea.md")); string(text) != "one" {
		t.Errorf("%q", text)
	}
}

func TestTheFirstLooseNoteMakesTheNotesFolder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "qbs-notes")
	disk := data.Disk{NotesFolders: func() ([]string, error) { return []string{folder}, nil }}
	if found, err := disk.Loose(); err != nil || found.Paths != nil {
		t.Errorf("%+v %v", found, err)
	}
	files, err := disk.LooseFiles(&sync.Mutex{})
	if err == nil {
		err = files.Write("loose/Loose notes/idea.md", []byte("one"), "")
	}
	if text, _ := os.ReadFile(filepath.Join(folder, "Loose notes", "idea.md")); err != nil || string(text) != "one" {
		t.Errorf("%q %v", text, err)
	}
}
