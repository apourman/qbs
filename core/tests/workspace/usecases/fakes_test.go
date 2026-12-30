package usecases_test

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing/fstest"

	shared "github.com/apourman/qbs/core/shared/domain"
	workspace "github.com/apourman/qbs/core/workspace/domain"
)

// disk keeps files in memory, under their absolute paths without the leading
// slash. Paths are kept and answered with slashes, as Windows takes them too. A
// symbolic link is a path in links, and a Windows junction one in
// junctions, with what it leads to. A path in opens opens that folder, whatever
// Resolve says of it.
type disk struct {
	files     fstest.MapFS
	links     map[string]string
	junctions map[string]string
	opens     map[string]string
}

func newDisk(contents map[string]string) disk {
	d := disk{fstest.MapFS{}, map[string]string{}, map[string]string{}, map[string]string{}}
	for path, data := range contents {
		_ = d.Write(path, []byte(data))
	}
	return d
}

func key(path string) string { return strings.TrimPrefix(filepath.ToSlash(path), "/") }

// text is the file at path, or "(none)".
func (d disk) text(path string) string {
	data, err := d.Read(path)
	if err != nil {
		return "(none)"
	}
	return string(data)
}

func (d disk) Read(path string) ([]byte, error) { return d.files.ReadFile(key(path)) }

func (d disk) Stat(path string) (fs.FileInfo, error) {
	target, err := d.Resolve(path)
	if err != nil {
		return nil, err
	}
	if to, junction := d.junctions[target]; junction {
		target = to
	}
	return d.files.Stat(key(target))
}

func (d disk) Lstat(path string) (fs.FileInfo, error) {
	path = filepath.ToSlash(path)
	if _, link := d.links[path]; link {
		return fstest.MapFS{"link": {Mode: fs.ModeSymlink}}.Lstat("link")
	}
	// As Go does on Windows, a junction is irregular, not a link.
	if _, junction := d.junctions[path]; junction {
		return fstest.MapFS{"junction": {Mode: fs.ModeIrregular}}.Lstat("junction")
	}
	return d.files.Stat(key(path))
}

func (d disk) Resolve(path string) (string, error) {
	path = filepath.ToSlash(path)
	if target, link := d.links[path]; link {
		path = target
	}
	// As on Windows, a junction at the end of a path is not followed.
	if _, junction := d.junctions[path]; junction {
		return path, nil
	}
	_, err := d.files.Stat(key(path))
	return path, err
}

func (d disk) SameFile(a, b string) (bool, error) {
	var opened []string
	for _, path := range []string{a, b} {
		to, elsewhere := d.opens[filepath.ToSlash(path)]
		if !elsewhere {
			var err error
			if to, err = d.Resolve(path); err != nil {
				return false, err
			}
		}
		opened = append(opened, to)
	}
	return opened[0] == opened[1], nil
}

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

// notes finds a project's notes in the folder home, or beside its code without one.
type notes struct {
	disk disk
	home string
}

func (n notes) Execute(root string) (shared.Notes, error) {
	found := shared.Notes{Dir: n.home, Apart: n.home != "", Folders: map[string]shared.NoteFolder{}}
	for _, name := range shared.NoteFolders {
		path := root + "/." + name
		if found.Apart {
			path = n.home + "/" + name
		}
		info, err := n.disk.Stat(path)
		found.Folders[name] = shared.NoteFolder{Path: path, There: err == nil && info.IsDir()}
	}
	return found, nil
}
