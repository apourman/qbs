// Package usecases holds the skill catalog use cases: import, list, sync and
// remove skills kept in one catalog and copied to each harness target.
package usecases

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"

	skills "github.com/apourman/qbs/qbs/skills/domain"
)

// Entry is what a Store finds at dir/name.
type Entry struct {
	Dir   bool // a directory, not a file or a link
	Skill bool // holds SKILL.md
	Owner skills.Owner
}

// Store reads and writes skills, each the directory dir/name.
type Store interface {
	// Find returns the directory holding the skills at source and their
	// names: source itself when it holds SKILL.md, otherwise each child that
	// does. It refuses a skill that holds a symbolic link.
	Find(source string) (dir string, names []string, err error)
	// List returns the names of the skills in dir, sorted; a missing dir
	// has none.
	List(dir string) ([]string, error)
	// Stat reports what is at dir/name, or an error matching fs.ErrNotExist.
	Stat(dir, name string) (Entry, error)
	// Copy replaces to/name with a normalized copy of from/name owned by
	// owner.
	Copy(from, to, name string, owner skills.Owner) error
	// Install replaces to/name with a normalized Builtin copy of the skill
	// name in from.
	Install(from fs.FS, to, name string) error
	// Remove deletes dir/name.
	Remove(dir, name string) error
}

// ConfirmReplacement decides whether a skill the user owns in target may be
// replaced.
type ConfirmReplacement func(name, target string) (bool, error)

// Catalog keeps skills in Root and synchronizes them to each of Targets.
// qbs replaces only the copies it manages there; a nil ConfirmReplacement
// refuses to replace a user's copy, unless force says to.
type Catalog struct {
	Root    string
	Targets []string
	Store   Store
}

// Import copies the skill at source, or every child skill of a collection,
// into the catalog and synchronizes them. Replacing a catalog skill needs
// force.
func (c Catalog) Import(source string, force bool, confirm ConfirmReplacement) ([]string, error) {
	dir, names, err := c.Store.Find(source)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := skills.ValidateName(name); err != nil {
			return nil, err
		}
		if _, err := c.Store.Stat(c.Root, name); err == nil && !force {
			return nil, fmt.Errorf("skill %q already exists in the catalog; use --force to replace it", name)
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("inspect catalog skill %q: %w", name, err)
		}
	}
	if err := c.checkTargets(names, force, confirm); err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := c.Store.Copy(dir, c.Root, name, skills.User); err != nil {
			return names, fmt.Errorf("import skill %q: %w", name, err)
		}
	}
	return names, c.sync(names, force, confirm)
}

// List returns the catalog's skill names in lexical order.
func (c Catalog) List() ([]string, error) { return c.Store.List(c.Root) }

// Sync copies every catalog skill to each target.
func (c Catalog) Sync(confirm ConfirmReplacement) ([]string, error) {
	names, err := c.List()
	if err != nil {
		return nil, err
	}
	return names, c.sync(names, false, confirm)
}

// InstallBuiltins refreshes the catalog's copies of the skills shipped in
// from and retires builtin entries it no longer ships. A catalog skill the
// user imported under a shipped name stays.
func (c Catalog) InstallBuiltins(from fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(from, ".")
	if err != nil {
		return nil, fmt.Errorf("read embedded skill catalog: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if err := skills.ValidateName(name); err != nil {
			return nil, err
		}
		info, err := fs.Stat(from, path.Join(name, "SKILL.md"))
		if err == nil && !info.Mode().IsRegular() {
			err = errors.New("SKILL.md is not a regular file")
		}
		if err != nil {
			return nil, fmt.Errorf("embedded skill %q is invalid: %w", name, err)
		}
		names = append(names, name)
	}
	for _, name := range names {
		entry, err := c.Store.Stat(c.Root, name)
		if err == nil && entry.Owner != skills.Builtin {
			continue
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return names, fmt.Errorf("inspect catalog skill %q: %w", name, err)
		}
		if err := c.Store.Install(from, c.Root, name); err != nil {
			return names, fmt.Errorf("install embedded skill %q: %w", name, err)
		}
	}
	installed, err := c.List()
	if err != nil {
		return names, err
	}
	for _, name := range installed {
		if slices.Contains(names, name) {
			continue
		}
		if entry, err := c.Store.Stat(c.Root, name); err != nil || entry.Owner != skills.Builtin {
			continue
		}
		if err := c.Remove(name); err != nil {
			return names, fmt.Errorf("retire builtin skill %q: %w", name, err)
		}
	}
	return names, nil
}

// Remove deletes a catalog skill and the copies qbs manages in each target.
func (c Catalog) Remove(name string) error {
	if err := skills.ValidateName(name); err != nil {
		return err
	}
	if entry, err := c.Store.Stat(c.Root, name); errors.Is(err, fs.ErrNotExist) || err == nil && !entry.Skill {
		return fmt.Errorf("skill %q is not in the catalog", name)
	} else if err != nil {
		return err
	}
	for _, target := range c.Targets {
		if entry, err := c.Store.Stat(target, name); err == nil && entry.Owner == skills.Managed {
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

func (c Catalog) sync(names []string, force bool, confirm ConfirmReplacement) error {
	if err := c.checkTargets(names, force, confirm); err != nil {
		return err
	}
	for _, name := range names {
		if entry, err := c.Store.Stat(c.Root, name); err != nil || !entry.Skill {
			return fmt.Errorf("catalog skill %q is invalid: SKILL.md is required", name)
		}
	}
	for _, target := range c.Targets {
		for _, name := range names {
			entry, err := c.Store.Stat(target, name)
			if err == nil && entry.Owner != skills.Managed && !force && confirm != nil {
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
			if err := c.Store.Copy(c.Root, target, name, skills.Managed); err != nil {
				return fmt.Errorf("sync skill %q to %s: %w", name, target, err)
			}
		}
	}
	return nil
}

// checkTargets fails before anything changes when a target holds something
// under a skill's name that qbs may not replace.
func (c Catalog) checkTargets(names []string, force bool, confirm ConfirmReplacement) error {
	for _, name := range names {
		if err := skills.ValidateName(name); err != nil {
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
			if entry.Owner != skills.Managed && !force && confirm == nil {
				return fmt.Errorf("preserving unmanaged skill at %s; move it or import it into QBS before syncing", destination)
			}
		}
	}
	return nil
}
