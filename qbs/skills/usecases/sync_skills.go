package usecases

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	skills "github.com/apourman/qbs/qbs/skills/domain"
)

// SyncSkillsResult counts the copies a sync made and skipped, and the targets
// it copied to.
type SyncSkillsResult struct {
	Copied  int
	Skipped int
	Targets int
}

// SyncSkillsUseCase installs the built-in skills and copies the catalog to
// every target.
type SyncSkillsUseCase struct {
	dirs     skills.SkillDirs
	store    skills.Store
	builtins skills.Builtins
}

// NewSyncSkillsUseCase returns the use case over dirs, store and builtins.
func NewSyncSkillsUseCase(dirs skills.SkillDirs, store skills.Store, builtins skills.Builtins) SyncSkillsUseCase {
	return SyncSkillsUseCase{dirs, store, builtins}
}

// Execute installs the built-in skills into the catalog, then copies every
// catalog skill to each target. confirm asks about a user's copy there; nil
// refuses to replace it.
func (u SyncSkillsUseCase) Execute(confirm skills.ConfirmReplacement) (SyncSkillsResult, error) {
	catalog, err := skills.OpenCatalog(u.dirs, u.store)
	if err != nil {
		return SyncSkillsResult{}, err
	}
	if err := u.installBuiltins(catalog); err != nil {
		return SyncSkillsResult{}, err
	}
	names, err := u.store.List(catalog.Root)
	if err != nil {
		return SyncSkillsResult{}, err
	}
	skipped := 0
	if ask := confirm; ask != nil {
		confirm = func(name, target string) (bool, error) {
			replace, err := ask(name, target)
			if err == nil && !replace {
				skipped++
			}
			return replace, err
		}
	}
	if err := catalog.CopyToTargets(names, false, confirm); err != nil {
		return SyncSkillsResult{}, err
	}
	return SyncSkillsResult{Copied: len(names)*len(catalog.Targets) - skipped, Skipped: skipped, Targets: len(catalog.Targets)}, nil
}

// installBuiltins refreshes the catalog's copies of the shipped skills and
// retires builtin entries no longer shipped. A catalog skill the user imported
// under a shipped name stays.
func (u SyncSkillsUseCase) installBuiltins(catalog skills.Catalog) error {
	entries, err := fs.ReadDir(u.builtins, ".")
	if err != nil {
		return fmt.Errorf("read embedded skill catalog: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if err := skills.ValidateName(name); err != nil {
			return err
		}
		info, err := fs.Stat(u.builtins, path.Join(name, "SKILL.md"))
		if err == nil && !info.Mode().IsRegular() {
			err = errors.New("SKILL.md is not a regular file")
		}
		if err != nil {
			return fmt.Errorf("embedded skill %q is invalid: %w", name, err)
		}
		names = append(names, name)
	}
	for _, name := range names {
		entry, err := u.store.Stat(catalog.Root, name)
		if err == nil && entry.Owner != skills.Builtin {
			continue
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("inspect catalog skill %q: %w", name, err)
		}
		if err := u.store.Install(u.builtins, catalog.Root, name); err != nil {
			return fmt.Errorf("install embedded skill %q: %w", name, err)
		}
	}
	installed, err := u.store.List(catalog.Root)
	if err != nil {
		return err
	}
	for _, name := range installed {
		if slices.Contains(names, name) {
			continue
		}
		if entry, err := u.store.Stat(catalog.Root, name); err != nil || entry.Owner != skills.Builtin {
			continue
		}
		if err := catalog.Remove(name); err != nil {
			return fmt.Errorf("retire builtin skill %q: %w", name, err)
		}
	}
	return nil
}
