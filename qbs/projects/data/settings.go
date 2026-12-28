package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// Settings keeps the user's choices in a file below their home directory, Home.
type Settings struct{ Home string }

type settingsFile struct {
	Code  projects.CodeHome `json:"code"`
	Notes string            `json:"notes"`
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
	case file.Code != "" && file.Code.Refusal() != "":
		err = fmt.Errorf("it has no such code as %q", file.Code)
	case file.Notes != "" && !filepath.IsAbs(file.Notes):
		err = fmt.Errorf("its notes folder %q must start with /", file.Notes)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return projects.Settings{}, fmt.Errorf("qbs cannot read your choices. Correct or delete %s: %w", s.path(), err)
	}
	if file.Notes == "" {
		file.Notes = s.usualNotes()
	}
	return projects.Settings(file), nil
}

// usualNotes is ~/vault for those who have one. Its own folder comes first, so that a
// vault made later takes no notes from it.
func (s Settings) usualNotes() string {
	own, vault := filepath.Join(s.Home, "qbs-notes"), filepath.Join(s.Home, "vault")
	if _, err := os.Stat(own); err != nil {
		if info, err := os.Stat(vault); err == nil && info.IsDir() {
			return vault
		}
	}
	return own
}

// Save writes the file whole and then gives it its name, so a crash leaves the old one.
func (s Settings) Save(settings projects.Settings) error {
	data, err := json.MarshalIndent(settingsFile(settings), "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path()), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(s.path()), ".settings-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name()) // nothing is there once it is renamed
	_, err = file.Write(append(data, '\n'))
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), s.path())
}
