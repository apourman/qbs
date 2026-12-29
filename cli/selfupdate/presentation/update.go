// Package presentation runs qbs update for the CLI.
package presentation

import (
	"errors"
	"fmt"
	"io"
	"strings"

	overview "github.com/apourman/qbs/core/overview/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// UpdateQbs is the use case this command calls.
type UpdateQbs interface {
	Execute(version string) (string, error)
}

// ComparePart says whether something that qbs installs beside itself is installed.
type ComparePart interface {
	Execute() (shared.Part, error)
}

// ShowWindow says whether qbs's own window is installed.
type ShowWindow interface {
	Execute() (overview.ShownWindow, error)
}

// Commands holds the use cases of qbs update.
type Commands struct {
	UpdateQbs UpdateQbs
	// Synced compares each part that qbs sync installs.
	Synced     []ComparePart
	ShowWindow ShowWindow
}

// Run runs qbs update args. It prints the version installed, and the commands that update the
// other parts.
func (c Commands) Run(args []string, stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("update accepts an optional version")
	}
	version := ""
	if len(args) == 1 {
		version = args[0]
	}
	installed, err := c.UpdateQbs.Execute(version)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "updated qbs to %s\n", installed); err != nil {
		return err
	}
	if left := c.left(); len(left) > 0 {
		_, err = fmt.Fprintf(stdout, "To finish updating, run %s.\n", strings.Join(left, ", and "))
	}
	return err
}

// left names the commands for the other parts that are installed. One that cannot be read is
// left out: qbs itself is updated, and the app says what is older.
func (c Commands) left() (commands []string) {
	for _, compare := range c.Synced {
		if part, err := compare.Execute(); err == nil && part.Installed {
			commands = append(commands, "qbs sync for the skills, agents and shared instructions")
			break
		}
	}
	if window, err := c.ShowWindow.Execute(); err == nil && window.Installed {
		commands = append(commands, "qbs app --icon <folder> for the Windows window, with the folder that your icon opens")
	}
	return commands
}
