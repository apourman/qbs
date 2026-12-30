package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// Settings keeps the user's choices in a file below their home directory, Home.
type Settings struct{ Home string }

type settingsFile struct {
	Code  projects.CodeHome `json:"code"`
	Notes string            `json:"notes"`
	// EarlierNotes is left out of the file until the user moves their notes.
	EarlierNotes []string `json:"earlierNotes,omitempty"`
	// NoGitHub is left out of the file until the user disconnects GitHub.
	NoGitHub bool `json:"noGitHub,omitempty"`
}

func (s Settings) path() string { return filepath.Join(s.Home, ".config", "qbs", "settings.json") }

// Settings reads the file.
func (s Settings) Settings() (projects.Settings, error) {
	var file settingsFile
	data, err := os.ReadFile(s.path())
	if err == nil {
		err = json.Unmarshal(data, &file)
	}
	switch {
	case err != nil:
	case file.Code != "" && file.Code.ChoiceRefusal() != "":
		err = fmt.Errorf("it has no such code as %q", file.Code)
	case file.Notes != "" && !filepath.IsAbs(file.Notes):
		err = fmt.Errorf("its notes folder %q is not a whole path", file.Notes)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return projects.Settings{}, fmt.Errorf("qbs cannot read your choices. Correct or delete %s: %w", s.path(), err)
	}
	if file.Notes == "" {
		file.Notes = s.usualNotes()
	}
	return projects.Settings(file), nil
}

// NotesFolders returns every folder where an automatic save may have left its report:
// current, the notes folder, which is "" when the choices cannot be read, and the others.
// Those are the ones the user moved from, and both usual ones, for a move made before
// qbs remembered them.
func (s Settings) NotesFolders() (current string, others []string) {
	own, vault := s.usualFolders()
	chosen, err := s.Settings()
	if err != nil {
		return "", []string{vault, own}
	}
	return chosen.Notes, append(slices.Clone(chosen.EarlierNotes), vault, own)
}

func (s Settings) usualFolders() (own, vault string) {
	return filepath.Join(s.Home, "qbs-notes"), filepath.Join(s.Home, "vault")
}

// usualNotes looks for the folders the usual one is picked from.
func (s Settings) usualNotes() string {
	own, vault := s.usualFolders()
	_, err := os.Stat(own)
	info, noVault := os.Stat(vault)
	return projects.UsualNotes(own, vault, err == nil, noVault == nil && info.IsDir())
}

// Save writes the file.
func (s Settings) Save(settings projects.Settings) error {
	data, err := json.MarshalIndent(settingsFile(settings), "", "  ")
	if err != nil {
		return err
	}
	return keep(s.path(), string(data))
}

// keep writes text to a file only the user can read. It writes the file whole and then
// gives it its name, so a crash leaves the old one.
func keep(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".new-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name()) // nothing is there once it is renamed
	_, err = file.WriteString(text + "\n")
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
