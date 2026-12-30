package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Targets keeps where the notes are saved in the file at Path, which only the user can read.
type Targets struct {
	Path string
	mu   sync.Mutex
}

// target is a notes.Target in that file.
type target struct {
	Server, Repository string
	Off                bool
	Saved              time.Time
	Problem            string
	Why                shared.WhyNotSent
	Since              time.Time
}

// Targets implements notes.Targets.
func (t *Targets) Targets() (map[notes.SavingPlace]notes.Target, error) {
	rows, all := map[notes.SavingPlace]target{}, map[notes.SavingPlace]notes.Target{}
	text, err := os.ReadFile(t.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &rows)
	}
	if err != nil {
		return nil, fmt.Errorf("qbs cannot read where your notes are saved. Correct or delete %s: %w", t.Path, err)
	}
	for place, row := range rows {
		all[place] = notes.Target(row)
	}
	return all, nil
}

// Change implements notes.Targets.
func (t *Targets) Change(place notes.SavingPlace, change func(notes.Target) notes.Target) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	defer files.Hold(t.Path)()
	all, err := t.Targets()
	if err != nil {
		return err
	}
	was := all[place]
	if all[place] = change(was); all[place] == was {
		return nil
	}
	rows := map[notes.SavingPlace]target{}
	for place, one := range all {
		rows[place] = target(one)
	}
	text, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(t.Path, text)
}
