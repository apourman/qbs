// Package data makes a new project's folders on this computer and its
// repositories on Forgejo and GitHub.
package data

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// noteFolders are a project's note folders in its home. In its code folder each
// is a link whose name starts with a dot.
var noteFolders = []string{"backlog", "specs", "research", "artifacts"}

// card is the file in a project's home that says what qbs knows about it.
const card = "project.md"

// Disk makes projects in Folder, with their notes where Settings says.
type Disk struct {
	Folder   string
	Settings projects.SettingsStore
}

// Places reads the settings each time, since the user can change them while qbs runs.
func (d Disk) Places() (projects.Places, error) {
	settings, err := d.Settings.Settings()
	if err != nil {
		return projects.Places{Folder: d.Folder}, err
	}
	_, err = os.Stat(settings.Notes)
	return projects.Places{Folder: d.Folder, Notes: settings.Notes, NotesNew: errors.Is(err, fs.ErrNotExist)}, nil
}

// MakeNotes writes and removes a file to see whether it can.
func (Disk) MakeNotes(path string) error {
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return fmt.Errorf("%s is a file, not a folder.", path)
	}
	err := os.MkdirAll(path, 0o755)
	if err == nil {
		var file *os.File
		if file, err = os.CreateTemp(path, ".qbs-"); err == nil {
			err = errors.Join(file.Close(), os.Remove(file.Name()))
		}
	}
	if err != nil {
		return fmt.Errorf("qbs cannot write in %s: %w", path, err)
	}
	return nil
}

// Find looks for slug among the projects and in the notes.
func (d Disk) Find(slug string) (projects.Found, error) {
	var found projects.Found
	places, err := d.Places()
	if err != nil {
		return found, err
	}
	entries, err := os.ReadDir(d.Folder)
	if err != nil {
		return found, err
	}
	for _, entry := range entries {
		// Forgejo and GitHub take two names that differ in capitals as one.
		if strings.EqualFold(entry.Name(), slug) {
			found.Folder = entry.Name()
			if entry.Name() == slug {
				break
			}
		}
	}
	if found.Folder != "" {
		dir := filepath.Join(d.Folder, found.Folder)
		// A folder inside another repository must not answer with that one's.
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			if subjects, err := git(dir, nil, "log", "-2", "--format=%s"); err == nil {
				found.Commits = strings.Split(subjects, "\n")
			}
			if origin, err := (Checkout{}).Remote(dir, "origin"); err == nil {
				found.Code = projects.CodeAt(origin)
			}
		}
	}
	homes, err := os.ReadDir(places.Notes)
	if errors.Is(err, fs.ErrNotExist) {
		return found, nil
	}
	for _, entry := range homes {
		if !strings.EqualFold(entry.Name(), slug) {
			continue
		}
		home := filepath.Join(places.Notes, entry.Name())
		// The slash follows a home that is a link.
		if err := filepath.WalkDir(home+string(filepath.Separator), func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && filepath.Clean(path) != filepath.Join(home, card) {
				found.Notes = true
				return fs.SkipAll
			}
			return err
		}); err != nil {
			return found, err
		}
	}
	return found, err
}

// MakeHome makes the note folders, and writes the card anew so that it says
// what the user chose last.
func (d Disk) MakeHome(about projects.Card) (string, error) {
	places, err := d.Places()
	if err != nil {
		return "", err
	}
	home := filepath.Join(places.Notes, about.Slug)
	for _, name := range noteFolders {
		if err := os.MkdirAll(filepath.Join(home, name), 0o755); err != nil {
			return "", err
		}
	}
	code := filepath.Join(d.Folder, about.Slug)
	if user, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(code, user+string(filepath.Separator)); ok {
			code = "~/" + filepath.ToSlash(rest)
		}
	}
	asked, means := "", "While `save-online` is false, the automatic save keeps these notes on this computer."
	if about.SaveOnlineNotOffered {
		// The mark tells a later backup that it may ask. Without it, false is a choice.
		asked, means = "save-online-asked: false\n", "No backup was set up when qbs made this project, so its notes stay on this computer. To let a backup save them, change `save-online` to true."
	}
	text := fmt.Sprintf("---\nname: %q\ncode: %q\nsave-online: %v\n%s---\n\nqbs made this card. %s\n", about.Name, code, about.SaveOnline, asked, means)
	// Someone else may have put a link there, when the folder is one they can write in.
	root, err := os.OpenRoot(home)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return home, root.WriteFile(card, []byte(text), 0o644)
}

// MakeCode builds the folder under a hidden name and renames it once it has its
// first commit, so a folder called slug is always a whole project.
func (d Disk) MakeCode(slug, name, about string) (string, error) {
	places, err := d.Places()
	if err != nil {
		return "", err
	}
	home := filepath.Join(places.Notes, slug)
	dir, building := filepath.Join(d.Folder, slug), filepath.Join(d.Folder, ".qbs-new-"+slug)
	if _, err := os.Lstat(dir); err == nil {
		// One that the new-project skill started has no links yet.
		return dir, link(dir, home)
	}
	if err := os.RemoveAll(building); err != nil {
		return "", err
	}
	defer os.RemoveAll(building) // nothing is there once it is renamed
	if err := os.Mkdir(building, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(building, "README.md"), []byte("# "+name+"\n\n"+about+"\n"), 0o644); err != nil {
		return "", err
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "README.md"}, {"commit", "-q", "-m", projects.FirstCommit}} {
		if _, err := git(building, nil, args...); err != nil {
			return "", err
		}
	}
	if err := link(building, home); err != nil {
		return "", err
	}
	return dir, os.Rename(building, dir)
}

// link points dir's dot folders at the note folders in home. A folder that holds
// anything, and a link already there, stay as they are.
func link(dir, home string) error {
	for _, name := range noteFolders {
		at := filepath.Join(dir, "."+name)
		info, err := os.Lstat(at)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		case !info.IsDir():
			continue
		default:
			// qbs init leaves .backlog/items behind; Remove takes only what is empty.
			if items, err := os.Lstat(filepath.Join(at, "items")); err == nil && items.IsDir() {
				_ = os.Remove(filepath.Join(at, "items"))
			}
			if os.Remove(at) != nil {
				continue
			}
		}
		if err := os.Symlink(filepath.Join(home, name), at); err != nil {
			return err
		}
	}
	return nil
}
