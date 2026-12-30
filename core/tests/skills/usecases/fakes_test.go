package usecases_test

import (
	"io/fs"
	"maps"
	"slices"
	"testing/fstest"

	skills "github.com/apourman/qbs/core/skills/domain"
)

// store keeps each directory's skills in memory. A source holds its skills
// under its own name.
type store map[string]map[string]skills.Entry

func skill(owner skills.Owner) skills.Entry {
	return skills.Entry{Dir: true, Skill: true, Owner: owner}
}

func (s store) Find(source string) (string, []string, error) {
	return source, slices.Sorted(maps.Keys(s[source])), nil
}

func (s store) List(dir string) ([]string, error) { return slices.Sorted(maps.Keys(s[dir])), nil }

func (s store) Stat(dir, name string) (skills.Entry, error) {
	entry, ok := s[dir][name]
	if !ok {
		return entry, fs.ErrNotExist
	}
	return entry, nil
}

// Fingerprint finds every copy as qbs installed it; edited changes that.
func (s store) Fingerprint(dir, name string, _ bool) (string, error) {
	if _, ok := s[dir][name]; !ok {
		return "", fs.ErrNotExist
	}
	return asInstalled, nil
}

// Shipped finds what qbs ships as it was installed; newer changes that.
func (s store) Shipped(fs.FS, string) (string, error) { return asInstalled, nil }

func (s store) Record(dir, name string) error {
	entry := s[dir][name]
	entry.Installed = asInstalled
	s[dir][name] = entry
	return nil
}

const asInstalled = "as installed"

// edited is a store whose user changed the copies at these paths.
type edited struct {
	store
	paths []string
}

func (e edited) Fingerprint(dir, name string, copied bool) (string, error) {
	if slices.Contains(e.paths, dir+"/"+name) {
		return "edited", nil
	}
	return e.store.Fingerprint(dir, name, copied)
}

// newer is a store whose qbs ships other skills than those it installed.
type newer struct{ edited }

func (newer) Shipped(fs.FS, string) (string, error) { return "newer", nil }

func (s store) put(dir, name string, owner skills.Owner) {
	if s[dir] == nil {
		s[dir] = map[string]skills.Entry{}
	}
	s[dir][name] = skill(owner)
}

func (s store) Copy(_, to, name string, owner skills.Owner) error {
	s.put(to, name, owner)
	return nil
}

func (s store) Install(_ fs.FS, to, name string) error {
	s.put(to, name, skills.Builtin)
	return nil
}

func (s store) Remove(dir, name string) error {
	delete(s[dir], name)
	return nil
}

type skillDirs struct{}

func (skillDirs) Dirs() (string, []string, error) {
	return "catalog", []string{"claude", "codex"}, nil
}

func shipped(names ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for _, name := range names {
		files[name+"/SKILL.md"] = &fstest.MapFile{}
	}
	return files
}
