// Package usecases holds the agent use case: installing the built-in agents
// for each harness.
package usecases

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"

	agents "github.com/apourman/qbs/core/agents/domain"
)

// InstallAgentsUseCase installs the built-in agents in each harness's
// directory.
type InstallAgentsUseCase struct {
	catalog agents.BuiltinCatalog
	dirs    agents.HarnessDirs
	store   agents.Store
}

// NewInstallAgentsUseCase returns the use case over catalog, dirs and store.
func NewInstallAgentsUseCase(catalog agents.BuiltinCatalog, dirs agents.HarnessDirs, store agents.Store) InstallAgentsUseCase {
	return InstallAgentsUseCase{catalog, dirs, store}
}

// Execute renders every built-in agent for each harness that has a directory
// and writes it there, and deletes the files qbs generated there for retired
// agents. It changes nothing when a target already holds a file qbs did not
// generate, and returns how many files it wrote.
func (u InstallAgentsUseCase) Execute() (int, error) {
	catalog, err := u.catalog.Load()
	if err != nil {
		return 0, err
	}
	targets, err := u.dirs.Dirs()
	if err != nil {
		return 0, err
	}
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
			current, err := u.store.Read(destination)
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
			current, err := u.store.Read(destination)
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
		if err := u.store.Write(f.path, f.data); err != nil {
			return 0, fmt.Errorf("sync agent to %s: %w", f.path, err)
		}
	}
	for _, destination := range retired {
		if err := u.store.Remove(destination); err != nil {
			return 0, fmt.Errorf("remove retired agent %s: %w", destination, err)
		}
	}
	return len(files), nil
}
