package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/apourman/qbs"
	"github.com/apourman/qbs/internal/adapters/out/agentfiles"
	"github.com/apourman/qbs/internal/adapters/out/skillfiles"
	"github.com/apourman/qbs/internal/app/agents"
	"github.com/apourman/qbs/internal/app/skills"
)

func skillCatalog() (skills.Catalog, error) {
	root, targets, err := skillfiles.Dirs()
	return skills.Catalog{Root: root, Targets: targets, Store: skillfiles.Store{}}, err
}

func syncAll(input io.Reader, stdout io.Writer) error {
	catalog, err := skillCatalog()
	if err != nil {
		return err
	}
	skillCopies, skippedCopies, err := syncSkillCopies(catalog, input, stdout)
	if err != nil {
		return err
	}
	agentCount, err := syncAgents()
	if err != nil {
		return err
	}
	instructions, err := syncGlobalInstructions()
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "Synchronized %d skill copy/copies (%d skipped) and %d agent(s) globally\n", skillCopies, skippedCopies, agentCount); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Synchronized shared instructions: %s\n", strings.Join(instructions, ", "))
	return err
}

func syncAgents() (int, error) {
	catalog, err := agentfiles.Canonical()
	if err != nil {
		return 0, err
	}
	targets, err := agentfiles.Dirs()
	if err != nil {
		return 0, err
	}
	return agents.Sync(catalog, targets, agentfiles.Store{})
}

func importSkills(source string, force bool, input io.Reader, stdout io.Writer) error {
	catalog, err := skillCatalog()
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

func listSkills(stdout io.Writer) error {
	catalog, err := skillCatalog()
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

func syncSkills(input io.Reader, stdout io.Writer) error {
	catalog, err := skillCatalog()
	if err != nil {
		return err
	}
	copies, skipped, err := syncSkillCopies(catalog, input, stdout)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Synchronized %d skill copy/copies (%d skipped) across %d global target(s)\n", copies, skipped, len(catalog.Targets))
	return err
}

func syncSkillCopies(catalog skills.Catalog, input io.Reader, stdout io.Writer) (int, int, error) {
	if _, err := catalog.InstallBuiltins(qbs.BuiltinSkills()); err != nil {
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

func replacementPrompt(input io.Reader, output io.Writer) skills.ConfirmReplacement {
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

func removeSkill(name string, stdout io.Writer) error {
	catalog, err := skillCatalog()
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
