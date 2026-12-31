package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	backlogcli "github.com/apourman/qbs/cli/backlog/presentation"
	forgejocli "github.com/apourman/qbs/cli/forgejo/presentation"
	lanescli "github.com/apourman/qbs/cli/lanes/presentation"
	leftoverscli "github.com/apourman/qbs/cli/leftovers/presentation"
	notescli "github.com/apourman/qbs/cli/notes/presentation"
	overviewcli "github.com/apourman/qbs/cli/overview/presentation"
	projectscli "github.com/apourman/qbs/cli/projects/presentation"
	sandboxescli "github.com/apourman/qbs/cli/sandboxes/presentation"
	updatecli "github.com/apourman/qbs/cli/selfupdate/presentation"
	skillscli "github.com/apourman/qbs/cli/skills/presentation"
	usagecli "github.com/apourman/qbs/cli/usage/presentation"
	workspacecli "github.com/apourman/qbs/cli/workspace/presentation"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
)

const usage = `qbs — AI workspace and curated skill manager

Usage:
  qbs init
  qbs sync
  qbs app [--window | --icon] [folder]
  qbs setup
  qbs uninstall
  qbs bring <folder or address> [name] [--with <path>]... [--apply]
  qbs backlog
  qbs backlog new <title>
  qbs backlog write <number> <file>
  qbs backlog add <number> <file>
  qbs notes [kind]
  qbs notes move [memory] [--apply | --back | --delete-old [--with-missing]]
  qbs save [name]
  qbs sandboxes [setup | remove]
  qbs workers sign-in [codex | --console]
  qbs clean [--apply]
  qbs usage [--days N]
  qbs skills import <path> [--force]
  qbs skills list
  qbs skills sync
  qbs skills remove <name>

Options:
  -h, --help       show this help
      --version    show version

Commands:
  app [folder]     open one page with the work and notes of every project in the
                   folder; without one, the projects beside this one.
                   --window opens it in a window of its own, and --icon adds an
                   icon for that to the menu of a Linux desktop or, from WSL, to
                   the Windows Start menu, where it installs qbs's own window.
                   On Windows itself, --icon also installs qbs for your user and
                   puts it on your PATH
  setup            on Windows and Linux, install qbs for your user, as starting
                   the download qbs-setup does
  uninstall        take away what setup installed, or app --icon on Windows;
                   projects and notes stay
  backlog          open the board of this project; new adds an item and prints its
                   file, write puts the text of a file in the place of an item, and
                   add puts it at the end of one
  bring            show what bringing in a project from another folder, from WSL or
                   from its code server would copy, and what stays there; --apply
                   copies its code with its whole history, its notes and what
                   Claude remembers, to beside this project. --with <path> also
                   takes a file or folder that Git leaves out. Nothing changes in
                   the original
  notes [kind]     print the folder of this project's notes, or that of one kind:
                   backlog, specs, research, artifacts or memory
  notes move       show what moving this project's notes from its code folder to the
                   notes folder would do; --apply copies and compares them and uses
                   the new place. The old folder stays: --back uses it again, and
                   --delete-old deletes it, unless it alone has some notes, which
                   --with-missing then deletes too.
                   move memory does the same with what Claude remembers about the
                   project, and changes Claude's own settings for it
  save [name]      save this project's code in the Forgejo that qbs works with, as a
                   new private repository when it has none. The main branches that
                   are saved already are brought up to date
  sandboxes        say how the small virtual machines that agents work in are on
                   this computer; setup makes them ready, and remove takes
                   everything about them away
  workers sign-in  sign in to Claude once, for the chats and workers of every
                   project, with Claude's own command; with --console, to a
                   Console account at Claude's own prompt; with codex, to
                   Codex for workers, with Codex's own
  clean            list the worktrees, build output and temp folders old
                   sessions left; --apply removes those that may go
  usage            show the tokens Claude Code and Codex used in the last 7 days,
                   by project, agent and model; --days looks further back
  update [version] download and install the latest (or selected) release, and update
                   the skills, agents and shared instructions that are installed
`

// ClearReplacedQbs deletes what earlier updates could not.
type ClearReplacedQbs interface{ Execute() }

// Commands routes qbs invocations to the features' commands main wires in.
type Commands struct {
	// Version is the release this binary reports for --version.
	Version string
	// ClearReplacedQbs runs at each start.
	ClearReplacedQbs ClearReplacedQbs
	// InitWorkspace provisions a repository's local AI workspace for qbs init.
	InitWorkspace workspacecli.InitWorkspace
	// Skills runs the qbs skills commands.
	Skills skillscli.Commands
	// Backlog runs the qbs backlog commands.
	Backlog backlogcli.Commands
	// Overview runs the qbs app command.
	Overview overviewcli.Commands
	// Notes runs the qbs notes command.
	Notes notescli.Commands
	// Projects runs the qbs save and qbs bring commands.
	Projects projectscli.Commands
	// Forgejo runs qbs git-credential, which Git runs.
	Forgejo forgejocli.Commands
	// Sandboxes runs the qbs sandboxes command.
	Sandboxes sandboxescli.Commands
	// Workers runs the qbs workers command.
	Workers lanescli.Commands
	// Leftovers runs the qbs clean command.
	Leftovers leftoverscli.Commands
	// Usage runs the qbs usage command.
	Usage usagecli.Commands
	// Update runs the qbs update command, and qbs finish-update for an older qbs.
	Update updatecli.Commands
}

// Run dispatches a qbs invocation, reading input for interactive prompts. It
// returns an error suitable for display by the executable entry point.
func (c Commands) Run(args []string, input io.Reader, stdout, stderr io.Writer) error {
	c.ClearReplacedQbs.Execute()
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
		return c.Skills.Sync(input, stdout)
	case "init":
		if len(args) != 1 {
			return errors.New("init does not accept arguments")
		}
		return fromCurrentDirectory(func(dir string) error {
			return workspacecli.Init(c.InitWorkspace, dir, stdout, stderr)
		})
	case "app":
		return c.Overview.Run(args[1:], currentDirectory, stdout)
	case "setup":
		return c.Overview.SetUp(args[1:], stdout)
	case "uninstall":
		return c.Overview.Uninstall(args[1:], stdout)
	case "bring":
		return c.Projects.Bring(args[1:], currentDirectory, stdout)
	case "backlog":
		return c.Backlog.Run(args[1:], currentDirectory, stdout)
	case "notes":
		return c.Notes.Notes(args[1:], currentDirectory, stdout)
	case "save":
		return c.Projects.Save(args[1:], currentDirectory, stdout)
	case "git-credential":
		return c.Forgejo.GitCredential(args[1:], input, stdout)
	case "sandboxes":
		return c.Sandboxes.Sandboxes(args[1:], input, stdout)
	case "workers":
		return c.Workers.Workers(args[1:], stdout)
	case "clean":
		return c.Leftovers.Clean(args[1:], currentDirectory, stdout)
	case "usage":
		return c.Usage.Usage(args[1:], stdout, stderr)
	case "update":
		return c.Update.Run(args[1:], stdout)
	case selfupdate.FinishCommand:
		return c.Update.Finish(args[1:], stdout, stderr)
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
