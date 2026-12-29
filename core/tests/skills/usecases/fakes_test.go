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
