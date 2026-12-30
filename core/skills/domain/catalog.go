package domain

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// ConfirmReplacement decides whether a skill the user owns in target, a
// harness directory or the catalog, may be replaced.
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

// Inspect reports what is at dir/name, the catalog's or a target's, and whose
// it is: a copy that qbs installed and the user changed since is the user's.
// It changes no file.
//
// A copy from before qbs kept fingerprints counts as changed when it differs
// from what the catalog would give it. The catalog's own has nothing to be
// compared with, so it counts as unchanged.
func (c Catalog) Inspect(dir, name string) (Entry, error) {
	entry, err := c.Store.Stat(dir, name)
	if err != nil || entry.Owner == User {
		return entry, err
	}
	installed := entry.Installed
	if installed == "" {
		if dir == c.Root {
			return entry, nil
		}
		// An error leaves it empty, which matches nothing.
		installed, _ = c.Store.Fingerprint(c.Root, name, true)
	}
	// qbs installs only files it can read, so an error is a change too.
	if now, err := c.Store.Fingerprint(dir, name, false); err != nil || now != installed {
		entry.Owner, entry.Changed = User, true
	}
	return entry, nil
}

// RecordInstalled gives the unchanged copies in the targets from before qbs
// kept fingerprints one of their own. It runs before the catalog changes: a
// sync cut off after that would leave them differing from the catalog, as if
// the user had changed them.
func (c Catalog) RecordInstalled() error {
	names, err := c.Store.List(c.Root)
	if err != nil {
		return err
	}
	for _, target := range c.Targets {
		for _, name := range names {
			entry, err := c.Inspect(target, name)
			if err != nil || entry.Owner != Managed || entry.Installed != "" {
				continue // CheckTargets reports what cannot be inspected
			}
			if err := c.Store.Record(target, name); err != nil {
				return fmt.Errorf("record skill %s: %w", filepath.Join(target, name), err)
			}
		}
	}
	return nil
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
// imported under a shipped name stays. One that the user changed is replaced
// when confirm agrees; with a nil confirm it stays.
func (c Catalog) InstallBuiltins(from Builtins, confirm ConfirmReplacement) error {
	names, err := shippedNames(from)
	if err != nil {
		return err
	}
	for _, name := range names {
		entry, err := c.Inspect(c.Root, name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("inspect catalog skill %q: %w", name, err)
		}
		if entry.Changed && confirm != nil {
			replace, err := confirm(name, c.Root)
			if err != nil {
				return err
			}
			if !replace {
				continue
			}
		} else if err == nil && entry.Owner != Builtin {
			continue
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
		if entry, err := c.Inspect(c.Root, name); err != nil || entry.Owner != Builtin {
			continue
		}
		if err := c.Remove(name); err != nil {
			return fmt.Errorf("retire builtin skill %q: %w", name, err)
		}
	}
	return nil
}

// shippedNames returns the names of the skills in from, which are all sound.
func shippedNames(from Builtins) ([]string, error) {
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
		if err := ValidateName(name); err != nil {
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
	return names, nil
}

// Compare says whether the skills shipped in from are installed, and whether InstallBuiltins
// and CopyToTargets would change any without a question. It changes no file.
//
// Only the user's own copies, changed or imported, may differ. Where the catalog's is one of
// those, the targets get that one, so theirs are not compared. A target's copy of any catalog
// skill that the user changed is named all the same.
func (c Catalog) Compare(from Builtins) (shared.Part, error) {
	names, err := shippedNames(from)
	if err != nil {
		return shared.Part{}, err
	}
	var part shared.Part
	differs := false
	var uncompared []string // skills whose copies in the targets are not compared
	namedIfChanged := func(name string, entry Entry) {
		if entry.Changed && !slices.Contains(part.Changed, name) {
			part.Changed = append(part.Changed, name)
		}
	}
	for _, name := range names {
		shipped, err := c.Store.Shipped(from, name)
		if err != nil {
			return shared.Part{}, fmt.Errorf("read embedded skill %q: %w", name, err)
		}
		for _, dir := range append([]string{c.Root}, c.Targets...) {
			entry, err := c.Inspect(dir, name)
			if errors.Is(err, fs.ErrNotExist) {
				differs = true
				continue
			}
			if err != nil {
				return shared.Part{}, fmt.Errorf("inspect skill %s: %w", filepath.Join(dir, name), err)
			}
			namedIfChanged(name, entry)
			// InstallBuiltins replaces only a builtin: a copy that was imported from a
			// harness still has the mark of a managed one.
			if entry.Owner == User || dir == c.Root && entry.Owner != Builtin {
				part.Installed = part.Installed || entry.Changed
				if dir == c.Root {
					uncompared = append(uncompared, name)
					break
				}
				continue
			}
			part.Installed = true
			now := entry.Installed // an unchanged copy still is what was installed
			if now == "" {
				if now, err = c.Store.Fingerprint(dir, name, false); err != nil {
					return shared.Part{}, fmt.Errorf("read skill %s: %w", filepath.Join(dir, name), err)
				}
			}
			differs = differs || now != shipped
		}
	}
	installed, err := c.Store.List(c.Root)
	if err != nil {
		return shared.Part{}, err
	}
	for _, name := range installed {
		if slices.Contains(names, name) {
			continue
		}
		uncompared = append(uncompared, name)
		if entry, err := c.Inspect(c.Root, name); err == nil && entry.Owner == Builtin {
			part.Installed, differs = true, true // one to retire
		}
	}
	// qbs sync copies the whole catalog to the targets, imported skills included. A change
	// there is only named: it says nothing about installed or behind.
	for _, name := range uncompared {
		for _, target := range c.Targets {
			entry, err := c.Inspect(target, name)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return shared.Part{}, fmt.Errorf("inspect skill %s: %w", filepath.Join(target, name), err)
			}
			namedIfChanged(name, entry)
		}
	}
	part.Behind = part.Installed && differs
	return part, nil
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
			entry, err := c.Inspect(target, name)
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
			entry, err := c.Inspect(target, name)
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

// Remove deletes a catalog skill and the copies qbs manages in each target,
// leaving those that the user changed.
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
		if entry, err := c.Inspect(target, name); err == nil && entry.Owner == Managed {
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
