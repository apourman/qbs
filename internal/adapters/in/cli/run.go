package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	appagents "github.com/apourman/qbs/qbs/agents/usecases"
	backlogcli "github.com/apourman/qbs/qbs/backlog/presentation"
	skillscli "github.com/apourman/qbs/qbs/skills/presentation"
	workspacecli "github.com/apourman/qbs/qbs/workspace/presentation"
	appworkspace "github.com/apourman/qbs/qbs/workspace/usecases"
)

const usage = `qbs — AI workspace and curated skill manager

Usage:
  qbs init
  qbs sync
  qbs backlog [port]
  qbs backlog new <title>
  qbs skills import <path> [--force]
  qbs skills list
  qbs skills sync
  qbs skills remove <name>

Options:
  -h, --help       show this help
      --version    show version

Commands:
  update [version] download and install the latest (or selected) release
`

// Commands runs qbs invocations with the use cases qbs/cmd/qbs wires in.
type Commands struct {
	// Version is the release this binary reports for --version.
	Version string
	// Workspace provisions repositories, finds their backlog and installs
	// the shared instructions.
	Workspace appworkspace.Service
	// Skills runs the qbs skills commands.
	Skills skillscli.Commands
	// Agents installs the built-in agents.
	Agents appagents.Installer
	// Backlog runs the qbs backlog commands.
	Backlog backlogcli.Commands
	// Update installs release version, or the latest when it is empty, and
	// returns the version installed.
	Update func(version string) (string, error)
}

// Run dispatches a qbs invocation, reading input for interactive prompts. It
// returns an error suitable for display by the executable entry point.
func (c Commands) Run(args []string, input io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, err := io.WriteString(stdout, usage)
		return err
	}
	if args[0] == "--version" || args[0] == "-version" {
		_, err := fmt.Fprintf(stdout, "qbs %s\n", c.Version)
		return err
	}
	switch args[0] {
	case "sync":
		if len(args) != 1 {
			return errors.New("sync does not accept arguments")
		}
		return c.syncAll(input, stdout)
	case "init":
		if len(args) != 1 {
			return errors.New("init does not accept arguments")
		}
		return fromCurrentDirectory(func(dir string) error {
			return workspacecli.Init(c.Workspace, dir, stdout, stderr)
		})
	case "backlog":
		return c.Backlog.Run(args[1:], currentDirectory, stdout)
	case "update":
		if len(args) > 2 {
			return errors.New("update accepts an optional version")
		}
		version := ""
		if len(args) == 2 {
			version = args[1]
		}
		installed, err := c.Update(version)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "updated qbs to %s\n", installed)
		return err
	case "skills":
		return c.Skills.Run(args[1:], input, stdout)
	default:
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
}

var getwd = os.Getwd

func fromCurrentDirectory(run func(string) error) error {
	dir, err := currentDirectory()
	if err != nil {
		return err
	}
	return run(dir)
}

func currentDirectory() (string, error) {
	dir, err := getwd()
	if err != nil {
		return "", fmt.Errorf("could not determine current working directory: %w", err)
	}
	return dir, nil
}
