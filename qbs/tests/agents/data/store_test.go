package data_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentfiles "github.com/apourman/qbs/qbs/agents/data"
	agents "github.com/apourman/qbs/qbs/agents/domain"
	app "github.com/apourman/qbs/qbs/agents/usecases"
)

type dirs map[agents.Harness]string

func (d dirs) Dirs() (map[agents.Harness]string, error) { return d, nil }

// install is the use case over the real catalog and store, writing to targets.
func install(targets dirs) app.InstallAgentsUseCase {
	return app.NewInstallAgentsUseCase(agentfiles.BuiltinCatalog{}, targets, agentfiles.Store{})
}

func TestInstallRefreshesGeneratedFilesAndPreservesOthers(t *testing.T) {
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
		if n, err := install(targets).Execute(); err != nil || n != want {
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
			if _, err := install(targets).Execute(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("Execute error = %v, want %q", err, name)
			}
			if _, err := os.Stat(targets[agents.Codex]); !os.IsNotExist(err) {
				t.Fatalf("Execute wrote to another target before failing: %v", err)
			}
		})
	}
}
