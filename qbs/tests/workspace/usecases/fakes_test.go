package usecases_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing/fstest"

	workspace "github.com/apourman/qbs/qbs/workspace/domain"
)

// disk keeps files in memory, under their absolute paths without the leading
// slash. It has no links.
type disk struct{ files fstest.MapFS }

func newDisk(contents map[string]string) disk {
	d := disk{fstest.MapFS{}}
	for path, data := range contents {
		_ = d.Write(path, []byte(data))
	}
	return d
}

func key(path string) string { return strings.TrimPrefix(path, "/") }

// text is the file at path, or "(none)".
func (d disk) text(path string) string {
	data, err := d.Read(path)
	if err != nil {
		return "(none)"
	}
	return string(data)
}

func (d disk) Stat(path string) (fs.FileInfo, error)  { return d.files.Stat(key(path)) }
func (d disk) Lstat(path string) (fs.FileInfo, error) { return d.files.Stat(key(path)) }
func (d disk) Read(path string) ([]byte, error)       { return d.files.ReadFile(key(path)) }

func (d disk) Write(path string, data []byte) error {
	d.files[key(path)] = &fstest.MapFile{Data: data, Mode: 0o644}
	return nil
}

func (d disk) MkdirAll(path string) error {
	d.files[key(path)] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
	return nil
}

func (d disk) Remove(path string) error {
	delete(d.files, key(path))
	return nil
}

// git is the one repository repo, with the paths tracked in it.
type git struct {
	repo    workspace.Repository
	tracked []string
}

func (g git) Detect(string) (workspace.Repository, error) { return g.repo, nil }

func (g git) Tracked(_ string, paths ...string) ([]string, error) {
	return slices.DeleteFunc(slices.Clone(g.tracked), func(t string) bool { return !slices.Contains(paths, t) }), nil
}

// templates answers each name with "template <name>\n".
type templates struct{}

func (templates) Read(name string) ([]byte, error) { return []byte("template " + name + "\n"), nil }

type skillDirs struct{}

func (skillDirs) Dirs() (string, []string, error) {
	return "/home/catalog", []string{"/home/claude"}, nil
}

type instructionFiles struct{}

func (instructionFiles) InstructionFiles() (string, []string, error) {
	return "/home/rules.md", []string{"/home/AGENTS.md"}, nil
}

// linked is a linked worktree of the repository whose primary checkout is
// /repo.
var linked = workspace.Repository{Root: "/linked", CommonDir: "/repo/.git"}
