package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime/debug"
	"strconv"
	"strings"

	appagents "github.com/apourman/qbs/internal/app/agents"
	appbacklog "github.com/apourman/qbs/internal/app/backlog"
	appskills "github.com/apourman/qbs/internal/app/skills"
	appworkspace "github.com/apourman/qbs/internal/app/workspace"
)

// Version is set at build time with -ldflags. When QBS is installed with
// "go install ...@version", Go records the module version in the executable;
// use that value when no release-specific linker flag was supplied.
var Version = "dev"

func init() {
	if Version != "dev" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return
	}
	Version = strings.TrimPrefix(info.Main.Version, "v")
}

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

// Commands runs qbs invocations with the use cases cmd/qbs wires in.
type Commands struct {
	// Workspace provisions repositories, finds their backlog and installs
	// the shared instructions.
	Workspace appworkspace.Service
	// Skills returns the skill catalog and the harness targets it syncs to.
	Skills func() (appskills.Catalog, error)
	// BuiltinSkills holds the skills this release ships.
	BuiltinSkills fs.FS
	// Agents installs the built-in agents.
	Agents appagents.Installer
	// Backlog opens the backlog items kept in dir.
	Backlog func(dir string) appbacklog.Store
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
		_, err := fmt.Fprintf(stdout, "qbs %s\n", Version)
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
			return c.initialize(dir, stdout, stderr)
		})
	case "backlog":
		if len(args) > 1 && args[1] == "new" {
			if len(args) != 3 {
				return errors.New("backlog new needs one quoted title")
			}
			return fromCurrentDirectory(func(dir string) error {
				return c.newBacklogItem(dir, args[2], stdout)
			})
		}
		if len(args) > 2 {
			return errors.New("backlog accepts an optional port")
		}
		port := defaultBacklogPort
		if len(args) == 2 {
			p, err := strconv.Atoi(args[1])
			if err != nil {
				return fmt.Errorf("invalid backlog port %q", args[1])
			}
			port = p
		}
		return fromCurrentDirectory(func(dir string) error {
			return c.serveBacklog(dir, port, stdout)
		})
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
		return c.runSkills(args[1:], input, stdout)
	default:
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
}

func (c Commands) runSkills(args []string, input io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("skills requires one of: import, list, sync, remove")
	}
	switch args[0] {
	case "import":
		if len(args) < 2 || len(args) > 3 || (len(args) == 3 && args[2] != "--force") {
			return errors.New("skills import requires a path and optional --force")
		}
		return c.importSkills(args[1], len(args) == 3, input, stdout)
	case "list":
		if len(args) != 1 {
			return errors.New("skills list does not accept arguments")
		}
		return c.listSkills(stdout)
	case "sync":
		if len(args) != 1 {
			return errors.New("skills sync does not accept arguments")
		}
		return c.syncSkills(input, stdout)
	case "remove":
		if len(args) != 2 {
			return errors.New("skills remove requires exactly one name")
		}
		return c.removeSkill(args[1], stdout)
	default:
		return fmt.Errorf("unknown skills command %q", args[0])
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

func (c Commands) initialize(dir string, stdout, stderr io.Writer) error {
	root, warnings, err := c.Workspace.Init(dir)
	for _, warning := range warnings {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", warning)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Initialized Git worktree: %s\n", root)
	return err
}
