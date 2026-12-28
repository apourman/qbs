// Package presentation runs qbs update for the CLI.
package presentation

import (
	"errors"
	"fmt"
	"io"
)

// UpdateQbs is the use case this command calls.
type UpdateQbs interface {
	Execute(version string) (string, error)
}

// Run runs qbs update args with updateQbs and prints the version installed.
func Run(updateQbs UpdateQbs, args []string, stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("update accepts an optional version")
	}
	version := ""
	if len(args) == 1 {
		version = args[0]
	}
	installed, err := updateQbs.Execute(version)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "updated qbs to %s\n", installed)
	return err
}
