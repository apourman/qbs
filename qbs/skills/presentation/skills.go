// Package presentation runs the qbs skills and qbs sync commands for the CLI.
package presentation

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	appskills "github.com/apourman/qbs/qbs/skills/usecases"
)

// InstallAgents installs the built-in agents and returns how many files it
// wrote.
type InstallAgents interface {
	Execute() (int, error)
}

// Commands runs qbs skills against the catalog the composition root wires in.
type Commands struct {
	// Catalog returns the skill catalog and the harness targets it syncs to.
	Catalog func() (appskills.Catalog, error)
	// Builtins holds the skills this release ships.
	Builtins fs.FS
	// InstallAgents installs the built-in agents for qbs sync.
	InstallAgents InstallAgents
	// SyncInstructions installs the shared QBS instructions for qbs sync and
	// returns where.
	SyncInstructions func() ([]string, error)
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
	catalog, err := c.Catalog()
	if err != nil {
		return err
	}
	names, err := catalog.Import(source, force, replacementPrompt(input, stdout))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Imported and synchronized %d skill(s): %s\n", len(names), joinNames(names))
	return err
}

func (c Commands) listSkills(stdout io.Writer) error {
	catalog, err := c.Catalog()
	if err != nil {
		return err
	}
	names, err := catalog.List()
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "Catalog: %s\n", catalog.Root); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(stdout, "Global targets:"); err != nil {
		return err
	}
	for _, target := range catalog.Targets {
		if _, err := fmt.Fprintf(stdout, "  %s\n", target); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(stdout, "Skills:"); err != nil {
		return err
	}
	for _, name := range names {
		if _, err := fmt.Fprintf(stdout, "  %s\n", name); err != nil {
			return err
		}
	}
	return nil
}

func (c Commands) syncSkills(input io.Reader, stdout io.Writer) error {
	catalog, err := c.Catalog()
	if err != nil {
		return err
	}
	copies, skipped, err := c.syncCopies(catalog, input, stdout)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Synchronized %d skill copy/copies (%d skipped) across %d global target(s)\n", copies, skipped, len(catalog.Targets))
	return err
}

// syncCopies installs the built-in skills into catalog and copies every
// catalog skill to its targets, returning the copies made and skipped.
func (c Commands) syncCopies(catalog appskills.Catalog, input io.Reader, stdout io.Writer) (int, int, error) {
	if _, err := catalog.InstallBuiltins(c.Builtins); err != nil {
		return 0, 0, err
	}
	skipped := 0
	confirm := replacementPrompt(input, stdout)
	names, err := catalog.Sync(func(name, target string) (bool, error) {
		replace, err := confirm(name, target)
		if err == nil && !replace {
			skipped++
		}
		return replace, err
	})
	if err != nil {
		return 0, 0, err
	}
	return len(names)*len(catalog.Targets) - skipped, skipped, nil
}

func replacementPrompt(input io.Reader, output io.Writer) appskills.ConfirmReplacement {
	return func(name, target string) (bool, error) {
		if _, err := fmt.Fprintf(output, "Skill %q already exists in %s. Replace it? [y/N] ", name, target); err != nil {
			return false, err
		}
		var answer string
		if _, err := fmt.Fscanln(input, &answer); err != nil {
			if err == io.EOF {
				return false, nil
			}
			return false, err
		}
		return strings.EqualFold(strings.TrimSpace(answer), "y") || strings.EqualFold(strings.TrimSpace(answer), "yes"), nil
	}
}

func (c Commands) removeSkill(name string, stdout io.Writer) error {
	catalog, err := c.Catalog()
	if err != nil {
		return err
	}
	if err := catalog.Remove(name); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Removed skill %s from the catalog and managed targets\n", name)
	return err
}

func joinNames(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	result := names[0]
	for _, name := range names[1:] {
		result += ", " + name
	}
	return result
}
