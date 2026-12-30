// Package data makes a new project's folders on this computer and its
// repositories on Forgejo and GitHub.
package data

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/data"
	names "github.com/apourman/qbs/core/shared/domain"
)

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
	userHome, _ := os.UserHomeDir()
	card, _ := shared.ReadCard(filepath.Join(places.Notes, slug, names.NotesCard), userHome)
	found.Others = shared.OtherFolder(card.Code, filepath.Join(d.Folder, slug))
	if found.Notes, err = holdsNotes(places.Notes, slug); err != nil || found.Notes {
		return found, err
	}
	settings, err := d.Settings.Settings()
	// One that cannot be read, as on a drive that is away, stops nothing.
	for _, earlier := range settings.EarlierNotes {
		if there, err := holdsNotes(earlier, slug); err == nil && there {
			found.Notes = true
		}
	}
	// The usual folders may hold other things, so there only a home with a card counts.
	for _, usual := range usualNotesFolders() {
		if _, carded := shared.ReadCard(filepath.Join(usual, slug, names.NotesCard), userHome); carded {
			if there, err := holdsNotes(usual, slug); err == nil && there {
				found.Notes = true
			}
		}
	}
	return found, err
}

// usualNotesFolders returns both usual notes folders, which qbs looks in also after the
// user moved from one before qbs remembered that.
func usualNotesFolders() []string {
	userHome, _ := os.UserHomeDir()
	own, vault := Settings{Home: userHome}.usualFolders()
	return []string{vault, own}
}

// settled returns the home called slug whose card already puts the notes of the code in
// code there, or "". It looks in the order qbs finds notes in: current first.
func (d Disk) settled(current, slug, code string) (string, error) {
	settings, err := d.Settings.Settings()
	userHome, _ := os.UserHomeDir()
	for _, folder := range slices.Concat([]string{current}, settings.EarlierNotes, usualNotesFolders()) {
		home := filepath.Join(folder, slug)
		if card, ok := shared.ReadCard(filepath.Join(home, names.NotesCard), userHome); ok && card.NotesHere && shared.SameFolder(card.Code, code) {
			return home, err
		}
	}
	return "", err
}

// holdsNotes reports whether a home called slug, in any capitals, in the notes folder at
// notes holds anything but its card.
func holdsNotes(notes, slug string) (there bool, err error) {
	homes, err := os.ReadDir(notes)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	for _, entry := range homes {
		if !strings.EqualFold(entry.Name(), slug) {
			continue
		}
		home := filepath.Join(notes, entry.Name())
		// The slash follows a home that is a link.
		if err := filepath.WalkDir(home+string(filepath.Separator), func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && filepath.Clean(path) != filepath.Join(home, names.NotesCard) {
				there = true
				return fs.SkipAll
			}
			return err
		}); err != nil {
			return there, err
		}
	}
	return there, err
}

// MakeHome makes the note folders, and writes the card anew so that it says
// what the user chose last. A project that was only started keeps the home its card
// put its notes in.
func (d Disk) MakeHome(about projects.Card) (string, error) {
	places, err := d.Places()
	if err != nil {
		return "", err
	}
	code := filepath.Join(d.Folder, about.Slug)
	home, err := d.settled(places.Notes, about.Slug, code)
	if err != nil {
		return "", err
	}
	settled := home != ""
	if !settled {
		home = filepath.Join(places.Notes, about.Slug)
	}
	for _, name := range names.NoteFolders {
		if err := os.MkdirAll(filepath.Join(home, name), 0o755); err != nil {
			return "", err
		}
	}
	here, means := shared.NotesHere+"\n", "All of the project's notes are here: while `notes` is `here`, qbs looks for none beside its code."
	if _, kept := beside(code, home); kept && !settled {
		here, means = "", "The project's notes are beside its code."
	}
	if user, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(code, user+string(filepath.Separator)); ok {
			code = "~/" + filepath.ToSlash(rest)
		}
	}
	asked, online := "", "While `save-online` is false, the automatic save keeps these notes on this computer."
	if about.SaveOnlineNotOffered {
		// The mark tells a later backup that it may ask. Without it, false is a choice.
		asked, online = "save-online-asked: false\n", "No backup was set up when qbs made this project, so its notes stay on this computer. To let a backup save them, change `save-online` to true."
	}
	text := fmt.Sprintf("---\nname: %q\ncode: %q\n%ssave-online: %v\n%s---\n\nqbs made this card. %s\n\n%s\n", about.Name, code, here, about.SaveOnline, asked, means, online)
	// Someone else may have put a link there, when the folder is one they can write in.
	root, err := os.OpenRoot(home)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return home, root.WriteFile(names.NotesCard, []byte(text), 0o644)
}

// MakeCode builds the folder under a hidden name and renames it once it has its
// first commit, so a folder called slug is always a whole project.
func (d Disk) MakeCode(slug, name, about string) (string, error) {
	dir, building := filepath.Join(d.Folder, slug), filepath.Join(d.Folder, ".qbs-new-"+slug)
	if _, err := os.Lstat(dir); err == nil {
		places, err := d.Places()
		if err != nil {
			return "", err
		}
		useless, _ := beside(dir, filepath.Join(places.Notes, slug))
		for _, at := range useless {
			// qbs init leaves .backlog/items behind; Remove takes only a link or what is empty.
			if os.Remove(at) != nil {
				_ = os.Remove(filepath.Join(at, "items"))
				_ = os.Remove(at)
			}
		}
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
	return dir, os.Rename(building, dir)
}

// beside looks at the note folders beside the code in dir, for a project whose home is home.
// It answers as projects.Useless does.
func beside(dir, home string) (useless []string, kept bool) {
	var folders []projects.Beside
	for _, name := range names.NoteFolders {
		at := filepath.Join(dir, "."+name)
		if !shared.SameFolder(at, at) {
			continue // no folder, nor a link to one
		}
		folders = append(folders, projects.Beside{Path: at, OwnHome: shared.SameFolder(at, filepath.Join(home, name)), Empty: empty(at)})
	}
	return projects.Useless(folders)
}

// empty reports whether at is a folder, and no link, without a file in it or below.
func empty(at string) bool {
	return filepath.WalkDir(at, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			err = fs.ErrExist
		}
		return err
	}) == nil
}
