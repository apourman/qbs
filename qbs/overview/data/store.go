// Package data reads projects and their notes from the directories of one
// folder.
package data

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	overview "github.com/apourman/qbs/qbs/overview/domain"
	shared "github.com/apourman/qbs/qbs/shared/data"
)

// head is how much is read of a file whose start is enough: an HTML file for
// its title, a README for its first paragraph.
const head = 64 << 10

// skipped directories hold build output, not notes.
var skipped = map[string]bool{"node_modules": true, "bin": true, "obj": true}

// Store reads the projects directly inside Folder.
type Store struct {
	Folder string
	// Memories is where Claude keeps a directory for each project it worked in,
	// or "".
	Memories string
	// Removed holds a file for each project the user took off the list.
	Removed string
}

// special matches what Claude replaces with a dash when it names a project's
// directory after the project's path.
var special = regexp.MustCompile(`[^a-zA-Z0-9]`)

// Projects returns each directory holding a note folder, without the hidden ones.
func (s Store) Projects() ([]overview.Project, error) {
	entries, err := os.ReadDir(s.Folder)
	if err != nil {
		return nil, err
	}
	var projects []overview.Project
	for _, entry := range entries {
		if overview.Hidden(entry.Name()) {
			continue
		}
		if project := s.project(entry.Name()); len(project.Folders) > 0 {
			projects = append(projects, project)
		}
	}
	return projects, nil
}

// Project returns the project called name, a hidden one too, or an error matching
// fs.ErrNotExist. Only a name that the folder lists counts, so none leads out of it.
func (s Store) Project(name string) (overview.Project, error) {
	entries, err := os.ReadDir(s.Folder)
	if err != nil {
		return overview.Project{}, err
	}
	if slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() == name }) {
		if project := s.project(name); len(project.Folders) > 0 {
			return project, nil
		}
	}
	return overview.Project{}, fmt.Errorf("project %q: %w", name, fs.ErrNotExist)
}

// project reads which note folders the directory called name holds. A repository's start
// with a dot, and only those count there, since it may keep code in a directory
// called specs.
func (s Store) project(name string) overview.Project {
	dir := filepath.Join(s.Folder, name)
	prefixes := []string{"."}
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		prefixes = append(prefixes, "")
	}
	folders := map[string]string{}
	for _, name := range overview.Folders {
		for _, prefix := range prefixes {
			path := filepath.Join(dir, prefix+name)
			// Stat follows a link, so a linked folder counts too.
			if info, err := os.Stat(path); err == nil && info.IsDir() && !around(info, dir) {
				folders[name] = path
				break
			}
		}
	}
	if len(folders) > 0 {
		memory := filepath.Join(s.Memories, special.ReplaceAllString(dir, "-"), "memory")
		if info, err := os.Stat(memory); s.Memories != "" && err == nil && info.IsDir() {
			folders[overview.Memory] = memory
		}
	}
	_, err := os.Stat(s.mark(name))
	return overview.Project{Name: name, Dir: dir, Folders: folders, Removed: err == nil}
}

// mark is the file that says that the project called name is removed. As in Records, a
// hash names it, so projects of one name in two folders have each their own.
func (s Store) mark(name string) string {
	folder := s.Folder
	if real, err := filepath.EvalSymlinks(folder); err == nil { // one folder can have several names
		folder = real
	}
	return Records{s.Removed}.file(filepath.Join(folder, name))
}

// Remove writes the project's path in the file, for a person who looks there.
func (s Store) Remove(name string) error {
	if err := os.MkdirAll(s.Removed, 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.mark(name), []byte(filepath.Join(s.Folder, name)+"\n"), 0o600)
}

// Restore deletes that file, if there is one.
func (s Store) Restore(name string) error {
	if err := os.Remove(s.mark(name)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// secondName is where WSL shows its whole disk again.
const secondName = "/mnt/wslg/distro"

// around reports whether folder holds the project at dir, as only a link inside dir can.
// One that came with a project would open everything around it to its pages. The folders
// are compared, not their names, since one can have several.
func around(folder os.FileInfo, dir string) bool {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return true
	}
	for _, at := range []string{dir, secondName + dir} {
		for last := ""; at != last; at = filepath.Dir(at) {
			if info, err := os.Stat(at); err == nil && os.SameFile(info, folder) {
				return true
			}
			last = at
		}
	}
	return false
}

// Profile reads project's README and Git remotes.
func (s Store) Profile(project overview.Project) overview.Profile {
	var profile overview.Profile
	if root, err := os.OpenRoot(project.Dir); err == nil {
		defer root.Close()
		if file, err := regular(root, "README.md"); err == nil {
			defer file.Close()
			text, _ := io.ReadAll(io.LimitReader(file, head))
			profile.About = overview.Excerpt(string(text))
		}
	}
	for _, name := range overview.Folders {
		if real, err := filepath.EvalSymlinks(project.Folders[name]); err == nil && project.Folders[name] != "" {
			profile.NotesDir = filepath.Dir(real)
			break
		}
	}
	if _, err := os.Lstat(filepath.Join(project.Dir, ".git")); err != nil {
		return profile
	}
	git := func(args ...string) ([]byte, error) {
		cmd := exec.Command("git", append([]string{"-C", project.Dir, "config"}, args...)...)
		cmd.Env = shared.GitEnviron()
		return cmd.Output()
	}
	out, err := git("--local", "--get-regexp", `^remote\..*\.url$`)
	// Git exits with 1 when there is no remote, and with more when it could not look.
	var exit *exec.ExitError
	profile.Git = err == nil || errors.As(err, &exit) && exit.ExitCode() == 1
	for _, line := range strings.Split(string(out), "\n") {
		if _, remote, ok := strings.Cut(line, " "); ok {
			profile.Remotes = append(profile.Remotes, remote)
		}
	}
	forge, _ := git("--get", "forgejo.url")
	profile.Forge = strings.TrimSpace(string(forge))
	return profile
}

// Notes reads every note under project's folders, up to a limit on their size.
func (s Store) Notes(project overview.Project) ([]overview.Note, error) {
	var notes []overview.Note
	var problems []error
	var allowance shared.Allowance
	full := false
	for _, folder := range slices.Concat(overview.Folders, []string{overview.Memory}) {
		dir, ok := project.Folders[folder]
		if !ok || full || folder == "backlog" {
			continue
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		_ = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
			path := folder + "/" + name
			switch {
			case err != nil:
				problems = append(problems, fmt.Errorf("%s: %w", path, err))
			case entry.IsDir():
				if skipped[entry.Name()] {
					return fs.SkipDir
				}
			case overview.IsNote(path):
				note, err := read(root, project.Name, folder, name, &allowance)
				if err != nil {
					problems = append(problems, err)
					if full = errors.Is(err, shared.ErrFull); full {
						return fs.SkipAll
					}
					return nil
				}
				notes = append(notes, note)
			}
			return nil
		})
		root.Close()
	}
	return notes, errors.Join(problems...)
}

// Note reads the note at path in project.
func (s Store) Note(project overview.Project, path string) (overview.Note, error) {
	if !overview.IsNote(path) {
		return overview.Note{}, fmt.Errorf("note %q: %w", path, fs.ErrNotExist)
	}
	root, folder, name, err := open(project, path)
	if err != nil {
		return overview.Note{}, err
	}
	defer root.Close()
	return read(root, project.Name, folder, name, &shared.Allowance{})
}

// Open opens the regular file at path in project.
func (s Store) Open(project overview.Project, path string) (fs.File, error) {
	root, _, name, err := open(project, path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return regular(root, name)
}

// open returns the folder of project that path starts with, as a root nothing
// can be read outside of, even through a link inside it.
func open(project overview.Project, path string) (root *os.Root, folder, name string, err error) {
	folder, name, _ = strings.Cut(path, "/")
	dir, ok := project.Folders[folder]
	if !ok || name == "" {
		return nil, "", "", fmt.Errorf("%q: %w", path, fs.ErrNotExist)
	}
	root, err = os.OpenRoot(dir)
	return root, folder, name, err
}

func read(root *os.Root, project, folder, name string, allowance *shared.Allowance) (overview.Note, error) {
	file, err := regular(root, name)
	if err != nil {
		return overview.Note{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return overview.Note{}, err
	}
	var content io.Reader = file
	if strings.HasSuffix(name, ".html") {
		content = io.LimitReader(file, head)
	}
	text, err := allowance.Read(folder+"/"+name, content)
	if err != nil {
		return overview.Note{}, err
	}
	return overview.NewNote(project, folder+"/"+name, info.ModTime(), string(text)), nil
}

// regular opens name if it is an ordinary file. It checks first, because
// opening a named pipe would wait for a writer.
func regular(root *os.Root, name string) (*os.File, error) {
	info, err := root.Stat(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: %w", name, fs.ErrNotExist)
	}
	return root.Open(filepath.FromSlash(name))
}
