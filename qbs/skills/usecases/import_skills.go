// Package usecases holds the skill use cases: import, list, sync and remove
// skills kept in one catalog and copied to each harness target.
package usecases

import (
	"errors"
	"fmt"
	"io/fs"

	skills "github.com/apourman/qbs/qbs/skills/domain"
)

// ImportSkillsInput says which skills to import, and what may be replaced on
// the way.
type ImportSkillsInput struct {
	// Source is a skill, or a directory of skills.
	Source string
	// Force replaces a catalog skill, and a user's copy in a target.
	Force bool
	// Confirm asks about a user's copy in a target; nil refuses to replace it.
	Confirm skills.ConfirmReplacement
}

// ImportSkillsUseCase brings skills into the catalog.
type ImportSkillsUseCase struct {
	dirs  skills.SkillDirs
	store skills.Store
}

// NewImportSkillsUseCase returns the use case over dirs and store.
func NewImportSkillsUseCase(dirs skills.SkillDirs, store skills.Store) ImportSkillsUseCase {
	return ImportSkillsUseCase{dirs, store}
}

// Execute copies the skill at the source, or every child skill of a
// collection, into the catalog and then to each target, and returns their
// names. Replacing a catalog skill needs force.
func (u ImportSkillsUseCase) Execute(in ImportSkillsInput) ([]string, error) {
	catalog, err := skills.OpenCatalog(u.dirs, u.store)
	if err != nil {
		return nil, err
	}
	dir, names, err := u.store.Find(in.Source)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := skills.ValidateName(name); err != nil {
			return nil, err
		}
		if _, err := u.store.Stat(catalog.Root, name); err == nil && !in.Force {
			return nil, fmt.Errorf("skill %q already exists in the catalog; use --force to replace it", name)
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("inspect catalog skill %q: %w", name, err)
		}
	}
	if err := catalog.CheckTargets(names, in.Force, in.Confirm); err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := u.store.Copy(dir, catalog.Root, name, skills.User); err != nil {
			return nil, fmt.Errorf("import skill %q: %w", name, err)
		}
	}
	return names, catalog.CopyToTargets(names, in.Force, in.Confirm)
}
