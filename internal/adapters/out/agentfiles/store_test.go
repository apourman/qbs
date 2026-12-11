package agentfiles_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/internal/adapters/out/agentfiles"
	app "github.com/apourman/qbs/internal/app/agents"
	"github.com/apourman/qbs/internal/domain/agents"
)

func TestSyncRefreshesGeneratedFilesAndPreservesOthers(t *testing.T) {
	catalog, err := agentfiles.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	targets := map[agents.Harness]string{
		agents.Codex:    filepath.Join(root, "codex"),
		agents.OpenCode: filepath.Join(root, "opencode"),
		agents.Claude:   filepath.Join(root, "claude"),
	}
	want := 3 * len(catalog.Agents)
	for range 2 {
		if n, err := app.Sync(catalog, targets, agentfiles.Store{}); err != nil || n != want {
			t.Fatalf("Sync = %d, %v; want %d files", n, err, want)
		}
	}

	for name, setup := range map[string]func(path string) error{
		"preserving unmanaged agent file": func(path string) error { return os.WriteFile(path, []byte("mine\n"), 0o644) },
		"preserving non-regular agent":    func(path string) error { return os.Mkdir(path, 0o755) },
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			targets := map[agents.Harness]string{agents.Codex: filepath.Join(root, "codex"), agents.Claude: filepath.Join(root, "claude")}
			mine := filepath.Join(targets[agents.Claude], "implementer.md")
			if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := setup(mine); err != nil {
				t.Fatal(err)
			}
			if _, err := app.Sync(catalog, targets, agentfiles.Store{}); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("Sync error = %v, want %q", err, name)
			}
			if _, err := os.Stat(targets[agents.Codex]); !os.IsNotExist(err) {
				t.Fatalf("Sync wrote to another target before failing: %v", err)
			}
		})
	}
}
