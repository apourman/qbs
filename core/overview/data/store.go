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
	"slices"
	"strings"

	overview "github.com/apourman/qbs/core/overview/domain"
	shared "github.com/apourman/qbs/core/shared/data"
	names "github.com/apourman/qbs/core/shared/domain"
)

// head is how much is read of a file whose start is enough: an HTML file for
// its title, a README for its first paragraph.
const head = 64 << 10

// skipped directories hold build output, not notes.
var skipped = map[string]bool{"node_modules": true, "bin": true, "obj": true}

// Store reads the projects directly inside Folder.
type Store struct {
	Folder string
	// FindNotes says where each project's notes are.
	FindNotes overview.FindNotes
	// Removed holds a file for each project the user took off the list.
	Removed string
}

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

// project reads which note folders the project in the directory called name has.
func (s Store) project(name string) overview.Project {
	dir := filepath.Join(s.Folder, name)
	// When the notes folders cannot be read, which Setup says, it still finds those
	// beside the code.
	notes, _ := s.FindNotes.Execute(dir)
	folders := map[string]string{}
	// What Claude remembers makes nothing a project, nor does a folder with only a card.
	if slices.ContainsFunc(names.NoteFolders, func(kind string) bool { return notes.Folders[kind].There }) {
		for name, folder := range notes.Folders {
			if folder.There {
				folders[name] = folder.Path
			}
		}
	}
	_, err := os.Stat(s.mark(name))
	return overview.Project{Name: name, Dir: dir, NotesDir: notes.Dir, Folders: folders, Removed: err == nil}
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

// Remove makes the file.
func (s Store) Remove(name string) error {
	if err := os.MkdirAll(s.Removed, 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.mark(name), nil, 0o600)
}

// Restore deletes that file, if there is one.
func (s Store) Restore(name string) error {
	if err := os.Remove(s.mark(name)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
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
	for _, folder := range slices.Concat(names.NoteFolders, []string{names.Memory}) {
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
