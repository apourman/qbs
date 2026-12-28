// Package usecases holds the agent use case: installing the built-in agents
// for each harness.
package usecases

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"

	agents "github.com/apourman/qbs/qbs/agents/domain"
)

// Sync renders every agent in catalog for each harness in targets and
// installs it in that harness's directory, and deletes the files qbs
// generated there for retired agents. It changes nothing when a target already
// holds a file qbs did not generate, and returns how many files it wrote.
func Sync(catalog agents.Catalog, targets map[agents.Harness]string, store agents.Store) (int, error) {
	type file struct {
		path string
		data []byte
	}
	var files []file
	var retired []string
	for _, harness := range []agents.Harness{agents.Codex, agents.OpenCode, agents.Claude} {
		dir, ok := targets[harness]
		if !ok {
			continue
		}
		generated, err := agents.Generate(catalog, harness)
		if err != nil {
			return 0, err
		}
		for _, g := range generated {
			destination := filepath.Join(dir, path.Base(g.Path))
			current, err := store.Read(destination)
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case errors.Is(err, agents.ErrNotRegular):
				return 0, fmt.Errorf("preserving non-regular agent target at %s", destination)
			case err != nil:
				return 0, fmt.Errorf("inspect agent target %s: %w", destination, err)
			case !agents.IsGenerated(current):
				return 0, fmt.Errorf("preserving unmanaged agent file at %s", destination)
			}
			files = append(files, file{destination, g.Data})
		}
		for _, name := range catalog.Retired {
			destination := filepath.Join(dir, name+path.Ext(generated[0].Path))
			current, err := store.Read(destination)
			switch {
			case errors.Is(err, fs.ErrNotExist), errors.Is(err, agents.ErrNotRegular):
			case err != nil:
				return 0, fmt.Errorf("inspect retired agent %s: %w", destination, err)
			case agents.IsGenerated(current):
				retired = append(retired, destination)
			}
		}
	}
	for _, f := range files {
		if err := store.Write(f.path, f.data); err != nil {
			return 0, fmt.Errorf("sync agent to %s: %w", f.path, err)
		}
	}
	for _, destination := range retired {
		if err := store.Remove(destination); err != nil {
			return 0, fmt.Errorf("remove retired agent %s: %w", destination, err)
		}
	}
	return len(files), nil
}

// Installer installs the built-in agents in each harness's directory.
type Installer struct {
	// Catalog loads the built-in agent catalog.
	Catalog func() (agents.Catalog, error)
	// Dirs returns each harness's per-user agent directory.
	Dirs  func() (map[agents.Harness]string, error)
	Store agents.Store
}

// Install syncs the catalog to every harness directory and returns how many
// files it wrote.
func (i Installer) Install() (int, error) {
	catalog, err := i.Catalog()
	if err != nil {
		return 0, err
	}
	targets, err := i.Dirs()
	if err != nil {
		return 0, err
	}
	return Sync(catalog, targets, i.Store)
}
