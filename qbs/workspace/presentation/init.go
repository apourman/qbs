// Package presentation runs the workspace commands for the CLI.
package presentation

import (
	"fmt"
	"io"
)

// InitWorkspace is the use case behind qbs init.
type InitWorkspace interface {
	Execute(dir string) (root string, warnings []string, err error)
}

// Init runs qbs init from dir: it provisions the workspace, prints any
// warnings to stderr and the worktree root to stdout.
func Init(initWorkspace InitWorkspace, dir string, stdout, stderr io.Writer) error {
	root, warnings, err := initWorkspace.Execute(dir)
	for _, warning := range warnings {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", warning)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Initialized Git worktree: %s\n", root)
	return err
}
