// Package data keeps backlog items as files: <dir>/NNN-slug.md.
package data

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

var idPattern = regexp.MustCompile(`^[\w-]+$`)

// Store keeps the items in Dir.
type Store struct{ Dir string }

// List returns every item in the directory, up to a limit on their size.
func (s Store) List() ([]backlog.Item, error) {
	if err := s.folder(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil, err
	}
	items := []backlog.Item{}
	var problems []error
	var allowance shared.Allowance
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".md") {
			continue
		}
		data, err := read(filepath.Join(s.Dir, name), &allowance)
		if err != nil {
			problems = append(problems, err)
			if errors.Is(err, shared.ErrFull) {
				break
			}
			continue
		}
		items = append(items, parse(strings.TrimSuffix(name, ".md"), string(data)))
	}
	return items, errors.Join(problems...)
}

// Get reads item id; an id that is not a plain file name does not exist.
func (s Store) Get(id string) (backlog.Item, error) {
	file, err := s.file(id)
	if err != nil {
		return nil, err
	}
	data, err := read(file, &shared.Allowance{})
	if err != nil {
		return nil, err
	}
	return parse(id, string(data)), nil
}

// Read implements domain.Store.
func (Store) Read(text string) backlog.Item {
	item := parse("", text)
	delete(item, "id")
	delete(item, "version")
	return item
}

func read(path string, allowance *shared.Allowance) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return allowance.Read(filepath.Base(path), file)
}

// Put writes item to its id's file.
func (s Store) Put(item backlog.Item) (backlog.Item, error) {
	file, err := s.file(item["id"])
	if err != nil {
		return nil, err
	}
	data := serialize(item)
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return nil, err
	}
	item["version"] = version(data)
	return item, nil
}

// maxRefused is how many refused claims Add takes for claims that are held. Only others that
// add at the same moment hold one, so a folder that refuses more refuses every claim.
const maxRefused = 100

// Add writes item as the next numbered file. Several processes may add at
// once: each claims its number with an exclusive .NNN.claim file, then checks
// no item already has that number, so two items never share one.
func (s Store) Add(item backlog.Item) (backlog.Item, error) {
	if err := s.folder(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil, err
	}
	n := 0
	for _, e := range entries {
		n = max(n, backlog.Number(e.Name()))
	}
	for refused := 0; ; {
		n++
		item["id"] = backlog.ID(n, item["title"])
		num, _, _ := strings.Cut(item["id"], "-")
		claim := filepath.Join(s.Dir, "."+num+".claim")
		f, err := os.OpenFile(claim, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if os.IsExist(err) {
			continue
		}
		// Windows still holds a claim for a moment after its owner removed it, and then says
		// that access is denied. That number is taken too.
		if errors.Is(err, fs.ErrPermission) && refused < maxRefused {
			refused++
			continue
		}
		if err != nil {
			return nil, err
		}
		f.Close()
		if taken, _ := filepath.Glob(filepath.Join(s.Dir, num+"-*.md")); len(taken) > 0 {
			os.Remove(claim)
			continue
		}
		item, err = s.Put(item)
		os.Remove(claim)
		return item, err
	}
}

// folder reports whether Dir may hold items. A linked one may not: one that came with a
// project could lead anywhere. The .backlog around it may be a link, as to a notes vault.
func (s Store) folder() error {
	if info, err := os.Lstat(s.Dir); err == nil && !info.IsDir() {
		return fmt.Errorf("%s is a link or a file, not a folder of items: %w", s.Dir, fs.ErrNotExist)
	}
	return nil
}

// file returns where item id is or would be. A link is no item: one that came with a
// project could lead anywhere, or to something without an end.
func (s Store) file(id string) (string, error) {
	file := filepath.Join(s.Dir, id+".md")
	missing := fmt.Errorf("item %q: %w", id, fs.ErrNotExist)
	if !idPattern.MatchString(id) {
		return "", missing
	}
	if err := s.folder(); err != nil {
		return "", err
	}
	if info, err := os.Lstat(file); err == nil && !info.Mode().IsRegular() {
		return "", missing
	}
	return file, nil
}
