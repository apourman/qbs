// Package presentation runs the qbs skills and qbs sync commands for the CLI.
package presentation

import (
	"errors"
	"fmt"
	"io"
	"strings"

	shared "github.com/apourman/qbs/qbs/shared/presentation"
	skills "github.com/apourman/qbs/qbs/skills/domain"
	app "github.com/apourman/qbs/qbs/skills/usecases"
)

// ImportSkills is the use case behind qbs skills import.
type ImportSkills interface {
	Execute(in app.ImportSkillsInput) ([]string, error)
}

// ListSkills is the use case behind qbs skills list.
type ListSkills interface {
	Execute() (app.ListSkillsResult, error)
}

// SyncSkills is the use case behind qbs skills sync and qbs sync.
type SyncSkills interface {
	Execute(confirm skills.ConfirmReplacement) (app.SyncSkillsResult, error)
}

// RemoveSkill is the use case behind qbs skills remove.
type RemoveSkill interface {
	Execute(name string) error
}

// InstallAgents installs the built-in agents and returns how many files it
// wrote.
type InstallAgents interface {
	Execute() (int, error)
}

// SyncInstructions installs the shared QBS instructions and returns where.
type SyncInstructions interface {
	Execute() ([]string, error)
}

// Commands runs qbs skills and qbs sync with the use cases the composition
// root wires in.
type Commands struct {
	ImportSkills ImportSkills
	ListSkills   ListSkills
	SyncSkills   SyncSkills
	RemoveSkill  RemoveSkill
	// InstallAgents installs the built-in agents for qbs sync.
	InstallAgents InstallAgents
	// SyncInstructions installs the shared QBS instructions for qbs sync.
	SyncInstructions SyncInstructions
}

// Run dispatches qbs skills args, reading input for replacement prompts.
func (c Commands) Run(args []string, input io.Reader, stdout io.Writer) error {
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

func (c Commands) importSkills(source string, force bool, input io.Reader, stdout io.Writer) error {
	names, err := c.ImportSkills.Execute(app.ImportSkillsInput{Source: source, Force: force, Confirm: replacementPrompt(input, stdout)})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Imported and synchronized %d skill(s): %s\n", len(names), joinNames(names))
	return err
}

func (c Commands) listSkills(stdout io.Writer) error {
	list, err := c.ListSkills.Execute()
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "Catalog: %s\n", shared.Printable(list.Catalog)); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(stdout, "Global targets:"); err != nil {
		return err
	}
	for _, target := range list.Targets {
		if _, err := fmt.Fprintf(stdout, "  %s\n", shared.Printable(target)); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(stdout, "Skills:"); err != nil {
		return err
	}
	for _, name := range list.Names {
		if _, err := fmt.Fprintf(stdout, "  %s\n", shared.Printable(name)); err != nil {
			return err
		}
	}
	return nil
}

func (c Commands) syncSkills(input io.Reader, stdout io.Writer) error {
	synced, err := c.SyncSkills.Execute(replacementPrompt(input, stdout))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Synchronized %d skill copy/copies (%d skipped) across %d global target(s)\n", synced.Copied, synced.Skipped, synced.Targets)
	return err
}

func replacementPrompt(input io.Reader, output io.Writer) skills.ConfirmReplacement {
	return func(name, target string) (bool, error) {
		if _, err := fmt.Fprintf(output, "Skill %q already exists in %s. Replace it? [y/N] ", name, shared.Printable(target)); err != nil {
			return false, err
		}
		// One byte at a time: the next prompt reads the lines after this one.
		var line []byte
		next := make([]byte, 1)
		for {
			n, err := input.Read(next)
			line = append(line, next[:n]...)
			if err == io.EOF || (n == 1 && next[0] == '\n') {
				break
			}
			if err != nil {
				return false, err
			}
		}
		answer := strings.TrimSpace(string(line))
		return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes"), nil
	}
}

func (c Commands) removeSkill(name string, stdout io.Writer) error {
	if err := c.RemoveSkill.Execute(name); err != nil {
		return err
	}
	_, err := fmt.Fprintf(stdout, "Removed skill %s from the catalog and managed targets\n", shared.Printable(name))
	return err
}

// joinNames lists names on one line.
func joinNames(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	shown := make([]string, len(names))
	for i, name := range names {
		shown[i] = shared.Printable(name)
	}
	return strings.Join(shown, ", ")
}
