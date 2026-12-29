// Package presentation runs qbs update for the CLI.
package presentation

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	overview "github.com/apourman/qbs/core/overview/usecases"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	app "github.com/apourman/qbs/core/selfupdate/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// UpdateQbs replaces qbs itself.
type UpdateQbs interface {
	Execute(version string) (app.UpdatedQbs, error)
}

// HandOverUpdate has the installed qbs update the other parts.
type HandOverUpdate interface {
	Execute() app.HandedOver
}

// FinishUpdate updates the other parts to those of this qbs.
type FinishUpdate interface {
	Execute() []workflows.FinishedPart
}

// ComparePart says whether something that qbs installs beside itself is installed.
type ComparePart interface {
	Execute() (shared.Part, error)
}

// ShowWindow says whether qbs's own window is installed, and older.
type ShowWindow interface {
	Execute() (overview.ShownWindow, error)
}

// Commands holds the use cases of qbs update, and of qbs finish-update.
type Commands struct {
	UpdateQbs      UpdateQbs
	HandOverUpdate HandOverUpdate
	FinishUpdate   FinishUpdate
	// Synced compares each part that qbs sync installs.
	Synced     []ComparePart
	ShowWindow ShowWindow
}

// Run runs qbs update args. It prints the version installed, and what the installed qbs says
// of the other parts. When that one cannot update them, it prints the commands that do.
func (c Commands) Run(args []string, stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("update accepts an optional version")
	}
	version := ""
	if len(args) == 1 {
		version = args[0]
	}
	qbs, err := c.UpdateQbs.Execute(version)
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%w; run it again with sudo", err)
	}
	if err != nil {
		return err
	}
	said := fmt.Sprintf("updated qbs to %s\n", qbs.Version)
	if !qbs.Replaced {
		said = fmt.Sprintf("qbs %s is the latest version already\n", qbs.Version)
	}
	if _, err := io.WriteString(stdout, said); err != nil {
		return err
	}
	rest := c.HandOverUpdate.Execute()
	said = rest.Lines
	switch rest.Finish {
	case selfupdate.Unfinished:
		if left := c.left(); len(left) > 0 {
			said += fmt.Sprintf("To finish updating, run %s.\n", strings.Join(left, ", and "))
		}
	case selfupdate.NotAsRoot:
		again := "qbs update again"
		if version != "" { // that would install the latest
			again = "qbs sync"
		}
		said += fmt.Sprintf("To update the skills, agents and shared instructions, run %s without sudo.\n", again)
	}
	if _, err := io.WriteString(stdout, said); err != nil {
		return err
	}
	if rest.Finish == selfupdate.FinishedInPart {
		return ErrPartFailed
	}
	return nil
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
