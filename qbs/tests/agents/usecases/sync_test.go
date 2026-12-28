package usecases_test

import (
	"os"
	"path/filepath"
	"testing"

	agentfiles "github.com/apourman/qbs/qbs/agents/data"
	agents "github.com/apourman/qbs/qbs/agents/domain"
	app "github.com/apourman/qbs/qbs/agents/usecases"
)

func TestSyncRemovesRetiredAgentsItGenerated(t *testing.T) {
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

	// What an earlier qbs installed: the catalog with one more agent.
	older := catalog
	gone := catalog.Agents[0]
	gone.Name = "implementer"
	older.Agents = append([]agents.Agent{gone}, catalog.Agents...)
	older.Retired = nil
	if _, err := app.Sync(older, targets, agentfiles.Store{}); err != nil {
		t.Fatal(err)
	}
	// The user's own files: one under a retired name, and a renamed copy of a
	// generated agent.
	mine := filepath.Join(targets[agents.Claude], "merger.md")
	copied := filepath.Join(targets[agents.Claude], "my-implementer.md")
	generated, err := os.ReadFile(filepath.Join(targets[agents.Claude], "implementer.md"))
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{mine: []byte("mine\n"), copied: generated} {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := app.Sync(catalog, targets, agentfiles.Store{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(targets[agents.Codex], "implementer.toml"),
		filepath.Join(targets[agents.OpenCode], "implementer.md"),
		filepath.Join(targets[agents.Claude], "implementer.md"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("retired agent remains at %s: %v", path, err)
		}
	}
	for _, path := range []string{mine, copied} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("the user's file is gone: %v", err)
		}
	}
}
