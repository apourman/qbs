package data_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestAFolderOnAnotherComputerIsLeftAlone(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows has paths that lead to another computer")
	}
	home := t.TempDir()
	project := filepath.Join(home, "x")
	disk := data.Disk{Home: home, NotesFolders: func() ([]string, error) { return []string{filepath.Join(home, "notes")}, nil }}
	claude := data.ClaudeSettings{Moves: data.Moves{Disk: disk, Dir: filepath.Join(home, "memories")}}
	if err := os.MkdirAll(filepath.Join(project, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, away := range []string{`\\qbs.invalid\share\memory`, `/??/UNC/qbs.invalid/share/memory`, `\??\UNC\qbs.invalid\share\memory`} {
		if err := os.WriteFile(filepath.Join(project, ".claude", "settings.local.json"), []byte(shared.MemorySettings(away)), 0o644); err != nil {
			t.Fatal(err)
		}
		if kept := claude.Keeps(project); !kept.Unseen || kept.Dir != disk.ClaudeMemory(project) || filepath.VolumeName(kept.Dir) != filepath.VolumeName(home) {
			t.Errorf("%s: it looks in %+v", away, kept)
		}
		var refused notes.Refused
		if _, err := claude.Missing(project, filepath.Join(home, "notes", "x", "memory")); !errors.As(err, &refused) {
			t.Errorf("%s: it would change that: %v", away, err)
		}
	}
}
