// Package presentation runs qbs update for the CLI.
package presentation

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"runtime"
	"strings"

	overview "github.com/apourman/qbs/core/overview/usecases"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	app "github.com/apourman/qbs/core/selfupdate/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// The commands for the other parts, where they are not run by qbs update.
const (
	syncCommand = "qbs sync for the skills, agents and shared instructions"
	iconCommand = "qbs app --icon <folder> for the Windows window, with the folder that your icon opens"
)

// UpdateQbs replaces qbs itself.
type UpdateQbs interface {
	Execute(version string) (app.UpdatedQbs, error)
}

// HandOverUpdate has the installed qbs update the other parts.
type HandOverUpdate interface {
	Execute(report func(doing string)) app.HandedOver
}

// FinishUpdate updates the other parts to those of this qbs.
type FinishUpdate interface {
	Execute(report func(part string)) []workflows.FinishedPart
}

// ComparePart says whether something that qbs installs beside itself is installed.
type ComparePart interface {
	Execute() (shared.Part, error)
}

// ShowWindow says whether qbs's own window is installed, and older.
type ShowWindow interface {
	Execute(waits string) (overview.ShownWindow, error)
}

// FindWork says who is at work in the qbs apps that run, one line for each app.
type FindWork interface{ Execute() []string }

// Commands holds the use cases of qbs update, and of qbs finish-update.
type Commands struct {
	UpdateQbs      UpdateQbs
	HandOverUpdate HandOverUpdate
	FinishUpdate   FinishUpdate
	// Synced compares each part that qbs sync installs.
	Synced     []ComparePart
	ShowWindow ShowWindow
	FindWork   FindWork
	// Input is where the answer is read, where somebody is at work.
	Input io.Reader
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
	if goOn, err := c.askWhoIsAtWork(stdout); err != nil || !goOn {
		return err
	}
	qbs, err := c.UpdateQbs.Execute(version)
	if errors.As(err, new(shared.TakenForVirus)) {
		return errors.New(selfupdate.TakenForVirus)
	}
	if errors.Is(err, fs.ErrPermission) {
		if runtime.GOOS == "windows" {
			return fmt.Errorf("%w; run it again in a terminal that you open as administrator", err)
		}
		return fmt.Errorf("%w; run it again with sudo", err)
	}
	if err != nil {
		return err
	}
	said := fmt.Sprintf("updated qbs to %s\n", qbs.Version)
	if !qbs.Replaced {
		said = fmt.Sprintf("qbs %s is the latest version already\n", qbs.Version)
		if shared.Beta(qbs.Version) {
			said = fmt.Sprintf("qbs %s is a beta, and the release after it is not out yet\n", qbs.Version)
		}
	}
	if _, err := io.WriteString(stdout, said); err != nil {
		return err
	}
	rest := c.HandOverUpdate.Execute(func(string) {}) // each part gets a line soon enough
	said = rest.Lines
	switch rest.Finish {
	case selfupdate.Unfinished:
		if left := c.left(); len(left) > 0 {
			said += fmt.Sprintf("To finish updating, run %s.\n", strings.Join(left, ", and "))
		}
	case selfupdate.NotAsRoot:
		said += c.withoutSudo(version)
	case selfupdate.PutBack:
		return errors.New(selfupdate.TakenForVirus)
	}
	if _, err := io.WriteString(stdout, said); err != nil {
		return err
	}
	if rest.Finish == selfupdate.FinishedInPart {
		return ErrPartFailed
	}
	return nil
}

// askWhoIsAtWork has the user decide, where somebody is at work in a qbs that runs, since the
// new qbs takes its place by interrupting them. Only yes goes on: Enter, and no answer at all,
// is a no.
func (c Commands) askWhoIsAtWork(stdout io.Writer) (goOn bool, err error) {
	if c.FindWork == nil {
		return true, nil
	}
	atWork := c.FindWork.Execute()
	if len(atWork) == 0 {
		return true, nil
	}
	if _, err := fmt.Fprintf(stdout, "%s\nUpdate now? [y/N] ", strings.Join(atWork, "\n")); err != nil {
		return false, err
	}
	answer, _ := bufio.NewReader(c.Input).ReadString('\n')
	if !strings.HasSuffix(answer, "\n") {
		fmt.Fprintln(stdout)
	}
	if word := strings.ToLower(strings.TrimSpace(answer)); word == "y" || word == "yes" {
		return true, nil
	}
	_, err = fmt.Fprintln(stdout, "qbs is not updated.")
	return false, err
}

// withoutSudo says how the user finishes an update that was run with sudo.
func (c Commands) withoutSudo(version string) string {
	switch window := c.hasWindow(); {
	case version != "" && window: // qbs update would install the latest
		return fmt.Sprintf("To finish updating without sudo, run %s, and %s.\n", syncCommand, iconCommand)
	case version != "":
		return "To update the skills, agents and shared instructions, run qbs sync without sudo.\n"
	case window:
		return "To update the skills, agents, shared instructions and Windows window, run qbs update again without sudo.\n"
	default:
		return "To update the skills, agents and shared instructions, run qbs update again without sudo.\n"
	}
}

// hasWindow says whether the Windows window is installed. Where Windows does not say, it is
// taken not to be.
func (c Commands) hasWindow() bool {
	window, err := c.ShowWindow.Execute("")
	return err == nil && window.Installed
}

// left names the commands for the other parts that are installed. One that cannot be read is
// left out: qbs itself is updated, and the app says what is older.
func (c Commands) left() (commands []string) {
	for _, compare := range c.Synced {
		if part, err := compare.Execute(); err == nil && part.Installed {
			commands = append(commands, syncCommand)
			break
		}
	}
	if c.hasWindow() {
		commands = append(commands, iconCommand)
	}
	return commands
}
