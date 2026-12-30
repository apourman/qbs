package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// Targets keeps where the notes are saved in the file at Path, which only the user can read.
type Targets struct {
	Path string
	mu   sync.Mutex
}

// Targets implements notes.Targets.
func (t *Targets) Targets() (map[notes.SavingPlace]notes.Target, error) {
	all := map[notes.SavingPlace]notes.Target{}
	text, err := os.ReadFile(t.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &all)
	}
	if err != nil {
		return nil, fmt.Errorf("qbs cannot read where your notes are saved. Correct or delete %s: %w", t.Path, err)
	}
	return all, nil
}

// Change implements notes.Targets.
func (t *Targets) Change(place notes.SavingPlace, change func(notes.Target) notes.Target) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	all, err := t.Targets()
	if err != nil {
		return err
	}
	was := all[place]
	if all[place] = change(was); all[place] == was {
		return nil
	}
	text, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(t.Path), 0o700); err != nil {
		return err
	}
	return replaceFile(t.Path, text)
}
