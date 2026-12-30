package data_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentfiles "github.com/apourman/qbs/core/agents/data"
	agents "github.com/apourman/qbs/core/agents/domain"
	app "github.com/apourman/qbs/core/agents/usecases"
)

type dirs map[agents.Harness]string

func (d dirs) Dirs() (map[agents.Harness]string, error) { return d, nil }

func TestInstallRefreshesGeneratedFilesAndPreservesOthers(t *testing.T) {
	catalog, err := agentfiles.BuiltinCatalog{}.Load()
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
	installAgents := app.NewInstallAgentsUseCase(agentfiles.BuiltinCatalog{}, dirs(targets), agentfiles.Store{})
	for range 2 {
		if n, err := installAgents.Execute(); err != nil || n != want {
			t.Fatalf("Execute = %d, %v; want %d files", n, err, want)
		}
	}

	for name, setup := range map[string]func(path string) error{
		"preserving unmanaged agent file": func(path string) error { return os.WriteFile(path, []byte("mine\n"), 0o644) },
		"preserving non-regular agent":    func(path string) error { return os.Mkdir(path, 0o755) },
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			targets := map[agents.Harness]string{agents.Codex: filepath.Join(root, "codex"), agents.Claude: filepath.Join(root, "claude")}
			mine := filepath.Join(targets[agents.Claude], "researcher.md")
			if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := setup(mine); err != nil {
				t.Fatal(err)
			}
			installAgents := app.NewInstallAgentsUseCase(agentfiles.BuiltinCatalog{}, dirs(targets), agentfiles.Store{})
			if _, err := installAgents.Execute(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("Execute error = %v, want %q", err, name)
			}
			if _, err := os.Stat(targets[agents.Codex]); !os.IsNotExist(err) {
				t.Fatalf("Execute wrote to another target before failing: %v", err)
			}
		})
	}
}
