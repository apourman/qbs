package usecases_test

import (
	"io/fs"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// files are notes in memory. Before each change another program does meanwhile, if set.
type files struct {
	notes     map[string]string
	meanwhile func()
	// taken is a folder of a project, which no note may be moved into.
	taken string
}

func (f *files) Read(path string) ([]byte, error) {
	if text, ok := f.notes[path]; ok {
		return []byte(text), nil
	}
	return nil, fs.ErrNotExist
}

func (f *files) as(path, version string) bool {
	if f.meanwhile != nil {
		f.meanwhile()
	}
	text, ok := f.notes[path]
	return !ok && version == "" || ok && notes.Version([]byte(text)) == version
}

func (f *files) Write(path string, content []byte, version string) error {
	if !f.as(path, version) {
		return notes.ErrChanged
	}
	f.notes[path] = string(content)
	return nil
}

func (f *files) Move(from, to string) error {
	if f.taken != "" && strings.HasPrefix(to, f.taken) {
		return notes.ErrInProject
	}
	if _, ok := f.notes[to]; ok {
		return fs.ErrExist
	}
	if _, ok := f.notes[from]; !ok {
		return fs.ErrNotExist
	}
	f.notes[to] = f.notes[from]
	delete(f.notes, from)
	return nil
}

func (f *files) Delete(path, version string) error {
	if !f.as(path, version) {
		return notes.ErrChanged
	}
	delete(f.notes, path)
	return nil
}

const at = "research/a.md"
