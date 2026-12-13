// Package presentation runs qbs update for the CLI.
package presentation

import (
	"errors"
	"fmt"
	"io"

	"github.com/apourman/qbs/qbs/selfupdate/usecases"
)

// Run runs qbs update args with update and prints the version installed.
func Run(update usecases.Updater, args []string, stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("update accepts an optional version")
	}
	version := ""
	if len(args) == 1 {
		version = args[0]
	}
	installed, err := update(version)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "updated qbs to %s\n", installed)
	return err
}
