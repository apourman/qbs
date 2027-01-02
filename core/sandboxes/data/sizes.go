package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Sizes implements domain.Sizes with the file at Path.
type Sizes struct{ Path string }

type sizeFile struct {
	Memory     int `json:"memoryGB"`
	MostMemory int `json:"mostMemoryGB"`
	Disk       int `json:"diskGB"`
}

// Size reads the file.
func (s Sizes) Size() (shared.SandboxSize, error) {
	data, err := files.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return shared.UsualSandboxSize, nil
	}
	var file sizeFile
	if err == nil {
		err = json.Unmarshal(data, &file)
	}
	if err == nil && !shared.SandboxSize(file).Possible() {
		err = errors.New("no sandbox can have what it says")
	}
	if err != nil {
		return shared.SandboxSize{}, fmt.Errorf("qbs cannot read what sandboxes get. Correct or delete %s: %w", s.Path, err)
	}
	return shared.SandboxSize(file), nil
}

// Keep writes the file.
func (s Sizes) Keep(size shared.SandboxSize) error {
	data, err := json.MarshalIndent(sizeFile(size), "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	next := s.Path + ".new" // a crash leaves the old one
	if err := os.WriteFile(next, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return files.Rename(next, s.Path)
}
