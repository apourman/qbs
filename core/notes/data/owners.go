package data

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	shared "github.com/apourman/qbs/core/shared/data"
)

// owner says whose versions a repository holds. It is a file in the repository's folder,
// which Git does not look at and does not push.
type owner struct {
	// Folder is where the code of the project was when qbs last looked, without links, or
	// the notes folder for the notes of no project.
	Folder string
	Loose  bool `json:",omitempty"`
	// Home is the project's folder in the notes folder, and Card the text of the card in it,
	// when its notes were there.
	Home string `json:",omitempty"`
	Card string `json:",omitempty"`
	// Foreign names the kinds of notes that ever were in a folder that was not the project's own,
	// with a space between them.
	Foreign string `json:",omitempty"`
	// Since is when another project may have been at this place: a yes on a card from before
	// does not count.
	Since time.Time `json:",omitzero"`
}

const ownerFile = "qbs.json"

// repositories is a folder with one of them for each owner.
type repositories string

func (r repositories) owner(name string) (owner, bool) {
	var of owner
	text, err := shared.ReadFile(filepath.Join(string(r), name, ownerFile))
	return of, err == nil && json.Unmarshal(text, &of) == nil
}

func (r repositories) setOwner(name string, of owner) error {
	text, err := json.Marshal(of)
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(string(r), name, ownerFile), text)
}

// replaceFile writes a file whole or not at all, since another qbs may read it now.
func replaceFile(at string, text []byte) error {
	file, err := os.CreateTemp(filepath.Dir(at), filepath.Base(at)+".*")
	if err != nil {
		return err
	}
	_, err = file.Write(text)
	if err = errors.Join(err, file.Close()); err == nil {
		err = shared.Rename(file.Name(), at)
	}
	if err != nil {
		_ = os.Remove(file.Name())
	}
	return err
}

func (r repositories) owners() map[string]owner {
	entries, _ := os.ReadDir(string(r))
	all := map[string]owner{}
	for _, entry := range entries {
		if of, ok := r.owner(entry.Name()); ok {
			all[entry.Name()] = of
		}
	}
	return all
}

// free returns the name for a new repository of folder, which begins with start.
func (r repositories) free(start, folder string) string {
	letters := []rune(start)
	for of := folder; ; of += "\x00" {
		hash := sha256.Sum256([]byte(of))
		name := string(letters[:min(len(letters), 60)]) + "-" + hex.EncodeToString(hash[:6]) + ".git"
		// One without an owner is being made this moment, by another qbs for the same folder.
		if _, owned := r.owner(name); !owned {
			return name
		}
	}
}

// A mark is a file in a folder that names the repository with its versions, so that they are
// found when the folder has another name or place, and no other folder that gets its name has
// them. A line is one qbs's: that of Windows and that of WSL each have versions of their own.
const mark = "qbs-versions"

// markFile returns where the mark of folder belongs: in its Git folder, where Git does not
// see it and a clone does not get it. It is "" where there is none of the folder's own, such
// as in a submodule.
func markFile(folder string) string {
	git := filepath.Join(folder, ".git")
	switch info, err := os.Lstat(git); {
	case errors.Is(err, fs.ErrNotExist):
		return filepath.Join(folder, "."+mark)
	case err == nil && info.IsDir():
		return filepath.Join(git, mark)
	case err == nil && info.Mode().IsRegular():
		if of := worktreeGit(folder); of != "" {
			return filepath.Join(of, mark)
		}
	}
	return ""
}

// worktreeGit returns the folder in which Git keeps what is of the linked worktree in folder
// alone, which goes when the worktree is removed, or "". Only one that names folder back
// counts, so a .git file that somebody else made has nothing written elsewhere.
func worktreeGit(folder string) string {
	text, _ := os.ReadFile(filepath.Join(folder, ".git"))
	dir, ok := strings.CutPrefix(strings.TrimSpace(string(text)), "gitdir: ")
	if !ok {
		return ""
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(folder, dir)
	}
	back, err := os.ReadFile(filepath.Join(dir, "gitdir"))
	at := filepath.FromSlash(strings.TrimSpace(string(back)))
	if !filepath.IsAbs(at) {
		at = filepath.Join(dir, at)
	}
	if err != nil || !shared.SameFolder(filepath.Dir(at), folder) {
		return ""
	}
	return dir
}

// stem is the name of the project that the repository name was made for.
func stem(name string) string { return name[:max(strings.LastIndex(name, "-"), 0)] }

// marks returns the names in the mark of folder, which may have become a Git repository since
// it got one.
func marks(folder string) []string {
	var names []string
	for _, at := range []string{markFile(folder), filepath.Join(folder, "."+mark)} {
		if info, err := os.Lstat(at); err != nil || !info.Mode().IsRegular() {
			continue
		}
		text, _ := os.ReadFile(at)
		for name := range strings.Lines(string(text)) {
			name = strings.TrimSpace(name)
			if filepath.IsLocal(name) && filepath.Base(name) == name && strings.HasSuffix(name, ".git") {
				names = append(names, name)
			}
		}
	}
	return names
}

func setMark(folder, name string) error {
	at := markFile(folder)
	if at == "" {
		return errors.New("the folder has no place for a mark")
	}
	names := marks(folder)
	if slices.Contains(names, name) {
		return nil
	}
	if info, err := os.Lstat(at); err == nil && !info.Mode().IsRegular() {
		return errors.New(at + " is no file of its own")
	}
	return os.WriteFile(at, []byte(strings.Join(append(names, name), "\n")+"\n"), 0o644)
}

// marked returns the repository that the mark of folder names, and whose it is, which find
// looks up. The mark of a copy names that of the folder it was copied from, which is not its
// own.
func marked(folder string, loose bool, find func(name string) (owner, bool)) (string, owner, bool) {
	var moved string
	var from owner
	for _, name := range marks(folder) {
		of, ok := find(name)
		switch {
		case !ok || of.Loose != loose:
		case of.Folder == folder || shared.SameFolder(of.Folder, folder): // it may have a new case
			return name, of, true
		case moved == "" && !slices.Contains(marks(of.Folder), name):
			moved, from = name, of
		}
	}
	return moved, from, moved != ""
}
