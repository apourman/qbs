// Package usecases holds the agent use case: installing the built-in agents
// for each harness.
package usecases

import (
	"errors"
	"fmt"
	"io/fs"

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
	files, former, err := agents.Targets(catalog, targets)
	if err != nil {
		return 0, err
	}
	for _, f := range files {
		current, err := u.store.Read(f.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case errors.Is(err, agents.ErrNotRegular):
			return 0, fmt.Errorf("preserving non-regular agent target at %s", f.Path)
		case err != nil:
			return 0, fmt.Errorf("inspect agent target %s: %w", f.Path, err)
		case !agents.IsGenerated(current):
			return 0, fmt.Errorf("preserving unmanaged agent file at %s", f.Path)
		}
	}
	var retired []string
	for _, destination := range former {
		current, err := u.store.Read(destination)
		switch {
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, agents.ErrNotRegular):
		case err != nil:
			return 0, fmt.Errorf("inspect retired agent %s: %w", destination, err)
		case agents.IsGenerated(current):
			retired = append(retired, destination)
		}
	}
	for _, f := range files {
		if err := u.store.Write(f.Path, f.Data); err != nil {
			return 0, fmt.Errorf("sync agent to %s: %w", f.Path, err)
		}
	}
	for _, destination := range retired {
		if err := u.store.Remove(destination); err != nil {
			return 0, fmt.Errorf("remove retired agent %s: %w", destination, err)
		}
	}
	return len(files), nil
}
