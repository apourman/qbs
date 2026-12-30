package data

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
)

// Checks implements domain.Checks with the file at Path.
type Checks struct{ Path string }

type checkFile struct {
	At     time.Time `json:"at"`
	Latest string    `json:"latest"`
	News   []string  `json:"news"`
}

// Kept reads the file.
func (c Checks) Kept() (selfupdate.Check, error) {
	data, err := os.ReadFile(c.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return selfupdate.Check{}, nil
	}
	var file checkFile
	if err == nil {
		err = json.Unmarshal(data, &file)
	}
	return selfupdate.Check(file), err
}

// Keep writes the file. One that breaks off half written counts as no check.
func (c Checks) Keep(check selfupdate.Check) error {
	data, err := json.MarshalIndent(checkFile(check), "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(c.Path, append(data, '\n'), 0o600)
}
