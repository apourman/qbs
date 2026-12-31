package data_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/notes/data"
)

// A folder of memories that settings name twice is named no more: the one left behind would be
// copied as the project's memories without a yes.
func TestUnpointTakesOutEveryFolderOfMemories(t *testing.T) {
	project := t.TempDir()
	file := filepath.Join(project, ".claude", "settings.local.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"autoMemoryDirectory": "~/keys", "theme": "plain", "autoMemoryDirectory": "~/keys"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (data.Brought{}).Unpoint(project); err != nil {
		t.Fatal(err)
	}
	if said, err := os.ReadFile(file); err != nil || strings.Contains(string(said), "keys") || !strings.Contains(string(said), `"theme": "plain"`) {
		t.Errorf("%s, %v", said, err)
	}
}
