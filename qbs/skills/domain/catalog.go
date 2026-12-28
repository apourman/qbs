package domain

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
)

// ConfirmReplacement decides whether a skill the user owns in target may be
// replaced.
type ConfirmReplacement func(name, target string) (bool, error)

// Catalog keeps skills in Root and copies them to each of Targets. qbs
// replaces and removes only the copies it manages there, unless told to.
type Catalog struct {
	Root    string
	Targets []string
	Store   Store
}

// OpenCatalog returns the catalog in the directories dirs finds, kept by
// store.
func OpenCatalog(dirs SkillDirs, store Store) (Catalog, error) {
	root, targets, err := dirs.Dirs()
	return Catalog{Root: root, Targets: targets, Store: store}, err
}

// CheckImport fails when a name may not come into the catalog: replacing a
// skill there needs force.
func (c Catalog) CheckImport(names []string, force bool) error {
	for _, name := range names {
		if err := ValidateName(name); err != nil {
			return err
		}
		if _, err := c.Store.Stat(c.Root, name); err == nil && !force {
			return fmt.Errorf("skill %q already exists in the catalog; use --force to replace it", name)
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("inspect catalog skill %q: %w", name, err)
		}
	}
	return nil
}

// InstallBuiltins refreshes the catalog's copies of the skills shipped in from
// and retires builtin entries it no longer ships. A catalog skill the user
// imported under a shipped name stays.
func (c Catalog) InstallBuiltins(from Builtins) error {
	entries, err := fs.ReadDir(from, ".")
	if err != nil {
		return fmt.Errorf("read embedded skill catalog: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if err := ValidateName(name); err != nil {
			return err
		}
		info, err := fs.Stat(from, path.Join(name, "SKILL.md"))
		if err == nil && !info.Mode().IsRegular() {
			err = errors.New("SKILL.md is not a regular file")
		}
		if err != nil {
			return fmt.Errorf("embedded skill %q is invalid: %w", name, err)
		}
		names = append(names, name)
	}
	for _, name := range names {
		entry, err := c.Store.Stat(c.Root, name)
		if err == nil && entry.Owner != Builtin {
			continue
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("inspect catalog skill %q: %w", name, err)
		}
		if err := c.Store.Install(from, c.Root, name); err != nil {
			return fmt.Errorf("install embedded skill %q: %w", name, err)
		}
	}
	installed, err := c.Store.List(c.Root)
	if err != nil {
		return err
	}
	for _, name := range installed {
		if slices.Contains(names, name) {
			continue
		}
		if entry, err := c.Store.Stat(c.Root, name); err != nil || entry.Owner != Builtin {
			continue
		}
		if err := c.Remove(name); err != nil {
			return fmt.Errorf("retire builtin skill %q: %w", name, err)
		}
	}
	return nil
}

// CopyToTargets copies each named catalog skill to each target. A user's copy
// there is replaced when force says to or confirm agrees; with a nil confirm
// it is refused.
func (c Catalog) CopyToTargets(names []string, force bool, confirm ConfirmReplacement) error {
	if err := c.CheckTargets(names, force, confirm); err != nil {
		return err
	}
	for _, target := range c.Targets {
		for _, name := range names {
			entry, err := c.Store.Stat(target, name)
			if err == nil && entry.Owner != Managed && !force && confirm != nil {
				replace, err := confirm(name, target)
				if err != nil {
					return err
				}
				if !replace {
					continue
				}
			} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("inspect skill target %s: %w", filepath.Join(target, name), err)
			}
			if err := c.Store.Copy(c.Root, target, name, Managed); err != nil {
				return fmt.Errorf("sync skill %q to %s: %w", name, target, err)
			}
		}
	}
	return nil
}

// CheckTargets fails before anything changes when a target holds something
// under a skill's name that qbs may not replace.
func (c Catalog) CheckTargets(names []string, force bool, confirm ConfirmReplacement) error {
	for _, name := range names {
		if err := ValidateName(name); err != nil {
			return err
		}
		for _, target := range c.Targets {
			destination := filepath.Join(target, name)
			entry, err := c.Store.Stat(target, name)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return fmt.Errorf("inspect skill target %s: %w", destination, err)
			}
			if !entry.Dir {
				return fmt.Errorf("preserving unmanaged skill target at %s", destination)
			}
			if entry.Owner != Managed && !force && confirm == nil {
				return fmt.Errorf("preserving unmanaged skill at %s; move it or import it into QBS before syncing", destination)
			}
		}
	}
	return nil
}

// Remove deletes a catalog skill and the copies qbs manages in each target.
func (c Catalog) Remove(name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	if entry, err := c.Store.Stat(c.Root, name); errors.Is(err, fs.ErrNotExist) || err == nil && !entry.Skill {
		return fmt.Errorf("skill %q is not in the catalog", name)
	} else if err != nil {
		return err
	}
	for _, target := range c.Targets {
		if entry, err := c.Store.Stat(target, name); err == nil && entry.Owner == Managed {
			if err := c.Store.Remove(target, name); err != nil {
				return fmt.Errorf("remove synchronized skill %s: %w", filepath.Join(target, name), err)
			}
		}
	}
	if err := c.Store.Remove(c.Root, name); err != nil {
		return fmt.Errorf("remove catalog skill %q: %w", name, err)
	}
	return nil
}
