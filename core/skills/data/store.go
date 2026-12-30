// Package data keeps skills as directories on disk and finds where
// the qbs catalog and each harness's global skills live.
package data

import (
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	skills "github.com/apourman/qbs/core/skills/domain"
)

const (
	managedMarker = ".qbs-managed"
	managedValue  = "managed by qbs\n"
	builtinMarker = ".qbs-builtin"
	builtinValue  = "builtin skill shipped with qbs\n"
	// installedMarker holds the fingerprint of what qbs installed. It is a
	// file of its own because older versions of qbs know their copies by the
	// exact contents of the other two.
	installedMarker = ".qbs-fingerprint"
)

// shippedBeforeMarker lists the fingerprint of every skill version qbs
// shipped before it marked its bundled skills.
//
//go:embed shipped-before-marker.txt
var shippedBeforeMarker string

// SkillDirs finds the skill directories from the environment.
type SkillDirs struct{}

// Dirs resolves the per-user catalog and the harness directories it syncs
// to. QBS_HOME and QBS_SKILL_TARGETS override them.
func (SkillDirs) Dirs() (catalog string, targets []string, err error) {
	root := os.Getenv("QBS_HOME")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", nil, fmt.Errorf("resolve user home: %w", err)
		}
		root = filepath.Join(home, ".qbs")
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", nil, fmt.Errorf("resolve QBS home: %w", err)
	}

	targets, err = defaultTargets()
	if err != nil {
		return "", nil, err
	}
	catalog = filepath.Join(root, "skills")
	for _, target := range targets {
		if filepath.Clean(target) == filepath.Clean(catalog) {
			return "", nil, fmt.Errorf("skill target %s must differ from the canonical catalog", target)
		}
	}
	return catalog, targets, nil
}

func defaultTargets() ([]string, error) {
	if configured := os.Getenv("QBS_SKILL_TARGETS"); configured != "" {
		var targets []string
		for _, target := range filepath.SplitList(configured) {
			if target == "" {
				continue
			}
			absolute, err := filepath.Abs(target)
			if err != nil {
				return nil, fmt.Errorf("resolve skill target %q: %w", target, err)
			}
			targets = append(targets, absolute)
		}
		if len(targets) == 0 {
			return nil, errors.New("QBS_SKILL_TARGETS does not contain a usable path")
		}
		return uniquePaths(targets), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user home: %w", err)
	}
	return []string{
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".claude", "skills"),
		filepath.Join(home, ".config", "opencode", "skills"),
	}, nil
}

func uniquePaths(paths []string) []string {
	seen := make(map[string]bool)
	var unique []string
	for _, path := range paths {
		clean := filepath.Clean(path)
		if !seen[clean] {
			seen[clean] = true
			unique = append(unique, clean)
		}
	}
	return unique
}

// Store keeps skills as directories, marking each copy qbs owns with a file
// inside it.
type Store struct{}

// Find returns the directory holding the skills at source and their names.
func (s Store) Find(source string) (string, []string, error) {
	absolute, err := filepath.Abs(source)
	if err != nil {
		return "", nil, fmt.Errorf("resolve skill source: %w", err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", nil, fmt.Errorf("inspect skill source: %w", err)
	}
	if !info.IsDir() {
		return "", nil, fmt.Errorf("skill source %s is not a directory", absolute)
	}
	dir, names := filepath.Dir(absolute), []string{filepath.Base(absolute)}
	if _, err := os.Stat(filepath.Join(absolute, "SKILL.md")); err != nil {
		dir = absolute
		if names, err = s.List(dir); err != nil {
			return "", nil, err
		}
		if len(names) == 0 {
			return "", nil, fmt.Errorf("%s contains no skill directories with SKILL.md", absolute)
		}
	}
	for _, name := range names {
		if err := refuseLinks(filepath.Join(dir, name)); err != nil {
			return "", nil, fmt.Errorf("validate skill %q: %w", name, err)
		}
	}
	return dir, names, nil
}

// List returns the names of the directories in dir holding SKILL.md.
func (Store) List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read skill directory: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, entry.Name(), "SKILL.md")); err == nil {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// Stat reports what is at dir/name.
func (Store) Stat(dir, name string) (skills.Entry, error) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return skills.Entry{}, err
	}
	_, err = os.Stat(filepath.Join(path, "SKILL.md"))
	entry := skills.Entry{Dir: info.IsDir(), Skill: err == nil}
	if marked(path, managedMarker, managedValue) {
		entry.Owner = skills.Managed
	} else if marked(path, builtinMarker, builtinValue) || shippedUnmarked(path, name) {
		entry.Owner = skills.Builtin
	} else {
		return entry, nil
	}
	installed, err := os.ReadFile(filepath.Join(path, installedMarker))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return skills.Entry{}, err
	}
	entry.Installed = strings.TrimSpace(string(installed))
	return entry, nil
}

// Fingerprint sums up the skill's files at dir/name.
func (Store) Fingerprint(dir, name string, copied bool) (string, error) {
	return fingerprint(filepath.Join(dir, name), copied)
}

// Shipped sums up the skill name in from as Install would leave it.
func (Store) Shipped(from fs.FS, name string) (string, error) {
	return sum(name, true,
		func(root string, visit fs.WalkDirFunc) error { return fs.WalkDir(from, root, visit) },
		func(path string) ([]byte, error) { return fs.ReadFile(from, path) })
}

// Record keeps the fingerprint of dir/name as what qbs installed there.
func (Store) Record(dir, name string) error { return record(filepath.Join(dir, name)) }

func record(path string) error {
	sum, err := fingerprint(path, false)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(path, installedMarker), []byte(sum+"\n"), 0o644)
}

// shippedUnmarked reports whether path holds, unchanged, a version of the
// skill name that qbs shipped before it marked its bundled skills. Catalogs
// were filled with qbs skills import then, so those copies carry no marker.
func shippedUnmarked(path, name string) bool {
	if !strings.Contains(shippedBeforeMarker, "\n"+name+" ") {
		return false
	}
	sum, err := fingerprint(path, true)
	return err == nil && strings.Contains(shippedBeforeMarker, "\n"+name+" "+sum+"\n")
}

// fingerprint sums up the skill in the directory dir.
func fingerprint(dir string, normalized bool) (string, error) {
	return sum(dir, normalized, filepath.WalkDir, os.ReadFile)
}

// sum hashes the files that walk finds below dir, with SKILL.md as it is or
// normalized as qbs copies it. It leaves out the qbs markers and what Python
// writes beside a skill's scripts when they run.
func sum(dir string, normalized bool, walk func(string, fs.WalkDirFunc) error, read func(string) ([]byte, error)) (string, error) {
	var lines []string
	err := walk(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() && entry.Name() == "__pycache__" {
			return fs.SkipDir
		}
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == managedMarker || relative == builtinMarker || relative == installedMarker {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		data, err := read(path)
		if err != nil {
			return err
		}
		if normalized && relative == "SKILL.md" {
			data = skills.Normalize(data)
		}
		lines = append(lines, fmt.Sprintf("%s %x\n", relative, sha256.Sum256(data)))
		return nil
	})
	sort.Strings(lines)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(lines, "")))), err
}

// Copy replaces to/name with from/name, refusing symbolic links and keeping
// file modes.
func (Store) Copy(from, to, name string, owner skills.Owner) error {
	return replace(filepath.Join(to, name), owner, func(staged string) error {
		return copyDirectory(filepath.Join(from, name), staged)
	})
}

// Install replaces to/name with the skill name in from.
func (Store) Install(from fs.FS, to, name string) error {
	return replace(filepath.Join(to, name), skills.Builtin, func(staged string) error {
		return copyEmbeddedDirectory(from, name, staged)
	})
}

// Remove deletes dir/name, moving it aside first, so one cut off leaves no
// half of it that looks like a change of the user's.
func (Store) Remove(dir, name string) error {
	temporary, err := os.MkdirTemp(dir, ".qbs-skill-")
	if err != nil {
		return err
	}
	return errors.Join(os.Rename(filepath.Join(dir, name), filepath.Join(temporary, name)), os.RemoveAll(temporary))
}

func marked(directory, marker, value string) bool {
	data, err := os.ReadFile(filepath.Join(directory, marker))
	return err == nil && string(data) == value
}

// replace stages the new copy beside destination, then swaps it in, so a
// failed copy leaves the old one, and one cut off leaves no half of either.
func replace(destination string, owner skills.Owner, copyTo func(string) error) error {
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	temporary, err := os.MkdirTemp(parent, ".qbs-skill-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	staged := filepath.Join(temporary, filepath.Base(destination))
	if err := copyTo(staged); err != nil {
		return err
	}
	if err := normalizeSkillFile(filepath.Join(staged, "SKILL.md")); err != nil {
		return err
	}
	for _, marker := range []string{builtinMarker, installedMarker} {
		if err := os.Remove(filepath.Join(staged, marker)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	switch owner {
	case skills.Managed:
		if err := os.WriteFile(filepath.Join(staged, managedMarker), []byte(managedValue), 0o644); err != nil {
			return err
		}
	case skills.Builtin:
		if err := os.WriteFile(filepath.Join(staged, builtinMarker), []byte(builtinValue), 0o644); err != nil {
			return err
		}
	}
	if owner != skills.User {
		if err := record(staged); err != nil {
			return err
		}
	}
	old := filepath.Join(temporary, ".old")
	if err := os.Rename(destination, old); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(staged, destination); err != nil {
		return errors.Join(err, os.Rename(old, destination))
	}
	return nil
}

func normalizeSkillFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	normalized := skills.Normalize(data)
	if string(normalized) == string(data) {
		return nil
	}
	return os.WriteFile(path, normalized, 0o644)
}

func copyDirectory(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links are not supported: %s", path)
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

func copyEmbeddedDirectory(source fs.FS, directory, destination string) error {
	return fs.WalkDir(source, directory, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(directory, filepath.FromSlash(path))
		if err != nil {
			return err
		}
		target := destination
		if relative != "." {
			target = filepath.Join(destination, relative)
		}
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(source, path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func refuseLinks(source string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links are not supported: %s", path)
		}
		return nil
	})
}
