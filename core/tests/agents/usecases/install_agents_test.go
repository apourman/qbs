package usecases_test

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"

	agentfiles "github.com/apourman/qbs/core/agents/data"
	agents "github.com/apourman/qbs/core/agents/domain"
	app "github.com/apourman/qbs/core/agents/usecases"
)

type catalogOf agents.Catalog

func (c catalogOf) Load() (agents.Catalog, error) { return agents.Catalog(c), nil }

type dirs map[agents.Harness]string

func (d dirs) Dirs() (map[agents.Harness]string, error) { return d, nil }

// memory is a Store over files by path, where a nil one is not a regular file.
type memory map[string][]byte

func (m memory) Read(path string) ([]byte, error) {
	data, ok := m[path]
	switch {
	case !ok:
		return nil, fs.ErrNotExist
	case data == nil:
		return nil, agents.ErrNotRegular
	}
	return data, nil
}

func (m memory) Write(path string, data []byte) error { m[path] = data; return nil }

func (m memory) Remove(path string) error { delete(m, path); return nil }

func TestInstallAgentsWritesEachHarnessOrChangesNothing(t *testing.T) {
	catalog := catalogOf{
		Version: 1,
		Models:  map[string]agents.ModelProfile{"fast": {Codex: "c", OpenCode: "o", Claude: "a"}},
		Agents: []agents.Agent{{Name: "reviewer", Description: "Reviews.", Model: "fast", Reasoning: "low",
			Permission: "read-only", Tools: []string{"read"}, Isolation: "shared", Prompt: "Review."}},
		Retired: []string{"merger"},
	}
	// OpenCode has no directory, so it is left out.
	targets := dirs{agents.Codex: "codex", agents.Claude: "claude"}
	mine := filepath.Join("claude", "reviewer.md")
	gone := filepath.Join("codex", "merger.toml")

	store := memory{}
	installAgents := app.NewInstallAgentsUseCase(catalog, targets, store)
	n, err := installAgents.Execute()
	if err != nil || n != 2 || len(store) != 2 || store[mine] == nil || store[filepath.Join("codex", "reviewer.toml")] == nil {
		t.Fatalf("Execute = %d, %v with %d files; want reviewer for Codex and Claude", n, err, len(store))
	}

	// A retired agent qbs generated goes.
	store[gone] = store[mine]
	n, err = installAgents.Execute()
	if _, kept := store[gone]; err != nil || n != 2 || kept {
		t.Fatalf("Execute = %d, %v, retired agent kept: %t", n, err, kept)
	}

	for name, theirs := range map[string][]byte{"unmanaged": []byte("mine\n"), "not a regular file": nil} {
		// Codex comes first and could be written and cleaned up, but Claude's
		// target is the user's.
		store := memory{gone: store[mine], mine: theirs}
		before := maps.Clone(store)
		installAgents := app.NewInstallAgentsUseCase(catalog, targets, store)
		n, err := installAgents.Execute()
		if err == nil || n != 0 || !maps.EqualFunc(store, before, bytes.Equal) {
			t.Errorf("%s: Execute = %d, %v leaving %d files; want an error and no change", name, n, err, len(store))
		}
	}
}

func TestInstallAgentsRemovesRetiredAgentsItGenerated(t *testing.T) {
	catalog, err := agentfiles.BuiltinCatalog{}.Load()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	targets := dirs{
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
	installAgents := app.NewInstallAgentsUseCase(catalogOf(older), targets, agentfiles.Store{})
	if _, err := installAgents.Execute(); err != nil {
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

	installAgents = app.NewInstallAgentsUseCase(catalogOf(catalog), targets, agentfiles.Store{})
	if _, err := installAgents.Execute(); err != nil {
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
