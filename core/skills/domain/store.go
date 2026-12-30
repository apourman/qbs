package domain

import "io/fs"

// Entry is what a Store finds at dir/name.
type Entry struct {
	Dir   bool // a directory, not a file or a link
	Skill bool // holds SKILL.md
	Owner Owner
	// Changed says that qbs installed this copy and the user changed it since.
	// Catalog.Inspect decides it; a Store leaves it false.
	Changed bool
	// Installed is the fingerprint of what qbs installed, empty for a copy
	// from before qbs kept one.
	Installed string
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
	// Owner is who put it there: Catalog.Inspect says whose it is now.
	Stat(dir, name string) (Entry, error)
	// Fingerprint sums up the skill's files at dir/name as they are now, or,
	// when copied says so, as Copy would leave them.
	Fingerprint(dir, name string, copied bool) (string, error)
	// Shipped returns the fingerprint that Install records for the skill name in from.
	Shipped(from fs.FS, name string) (string, error)
	// Record keeps the fingerprint of dir/name as it is now, as what qbs
	// installed there.
	Record(dir, name string) error
	// Copy replaces to/name with a normalized copy of from/name owned by
	// owner, and records the fingerprint of one that qbs owns.
	Copy(from, to, name string, owner Owner) error
	// Install replaces to/name with a normalized Builtin copy of the skill
	// name in from, and records its fingerprint.
	Install(from fs.FS, to, name string) error
	// Remove deletes dir/name.
	Remove(dir, name string) error
}

// SkillDirs finds the catalog's directory and the harness directories it is
// copied to.
type SkillDirs interface {
	Dirs() (catalog string, targets []string, err error)
}

// Builtins holds the skills this release ships, each the directory of its
// name.
type Builtins interface{ fs.FS }
