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

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// noteFolders are a project's note folders in the vault. In its code folder each
// is a link whose name starts with a dot.
var noteFolders = []string{"backlog", "specs", "research", "artifacts"}

// card is the file in a project's home that says what qbs knows about it.
const card = "project.md"

// Disk makes projects in Folder, with their notes in Vault while that exists.
type Disk struct{ Folder, Vault string }

// Places returns Folder, and Vault when there is one.
func (d Disk) Places() (folder, vault string) {
	if info, err := os.Stat(d.Vault); err != nil || !info.IsDir() {
		return d.Folder, ""
	}
	return d.Folder, d.Vault
}

// Find looks for slug among the projects and in the vault.
func (d Disk) Find(slug string) (projects.Found, error) {
	var found projects.Found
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
		}
	}
	home := filepath.Join(d.Vault, slug)
	err = filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && path != filepath.Join(home, card) {
			found.Notes = true
			return fs.SkipAll
		}
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return found, err
}

// MakeHome makes the note folders, and writes the card anew so that it says
// what the user chose last.
func (d Disk) MakeHome(about projects.Card) (string, error) {
	folder, vault := d.Places()
	if vault == "" {
		return "", nil
	}
	home := filepath.Join(vault, about.Slug)
	for _, name := range noteFolders {
		if err := os.MkdirAll(filepath.Join(home, name), 0o755); err != nil {
			return "", err
		}
	}
	code := filepath.Join(folder, about.Slug)
	if user, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(code, user+string(filepath.Separator)); ok {
			code = "~/" + filepath.ToSlash(rest)
		}
	}
	text := fmt.Sprintf("---\nname: %q\ncode: %q\nsave-online: %v\n---\n\nqbs made this card. While `save-online` is false, the automatic save keeps these notes on this computer.\n", about.Name, code, about.SaveOnline)
	return home, os.WriteFile(filepath.Join(home, card), []byte(text), 0o644)
}

// MakeCode builds the folder under a hidden name and renames it once it has its
// first commit, so a folder called slug is always a whole project.
func (d Disk) MakeCode(slug, name, about string) (string, error) {
	folder, vault := d.Places()
	dir, building := filepath.Join(folder, slug), filepath.Join(folder, ".qbs-new-"+slug)
	if _, err := os.Lstat(dir); err == nil {
		return dir, nil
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
	if vault != "" {
		for _, name := range noteFolders {
			if err := os.Symlink(filepath.Join(vault, slug, name), filepath.Join(building, "."+name)); err != nil {
				return "", err
			}
		}
	}
	return dir, os.Rename(building, dir)
}
