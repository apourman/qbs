package data

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// PutBack implements notes.Restores.
func (h *Histories) PutBack(name string, bring func(string) (string, error)) (notes.PutBack, error) {
	history, err := h.Loose()
	if name != "" {
		history, err = h.Of(name)
	}
	if err != nil {
		return notes.PutBack{}, err
	}
	return history.putBack(bring)
}

func (h *History) putBack(bring func(string) (string, error)) (done notes.PutBack, err error) {
	h.mu.Lock()
	err = h.learn()
	h.mu.Unlock()
	if err != nil {
		return done, err
	}
	// Notes can be changed meanwhile.
	if done.Commit, err = bring(h.repository); err != nil {
		return done, err
	}
	h.mu.Lock() // no version is made of half of them
	defer h.mu.Unlock()
	saved, err := h.tree(done.Commit)
	if err != nil {
		return done, err
	}
	found, err := h.find()
	if err != nil {
		return done, err
	}
	maps.DeleteFunc(saved, func(at, _ string) bool { return !notes.ComesBack(at, h.owner.Loose) || !h.mine(at) })
	whole := true
	if runtime.GOOS == "windows" {
		done.Unfit = shared.Unfit(slices.Sorted(maps.Keys(saved)))
		whole = len(done.Unfit) == 0
		// It names two that differ only in capitals together. One of those comes back.
		done.Unfit = slices.DeleteFunc(done.Unfit, func(at string) bool { return saved[at] == "" })
		maps.DeleteFunc(saved, func(at, _ string) bool { return slices.Contains(done.Unfit, at) })
	}
	records, err := h.logOf(done.Commit, "--no-renames")
	if err != nil {
		return done, err
	}
	changed := map[string]time.Time{}
	for _, r := range records {
		if changed[r.now].IsZero() { // the latest comes first
			changed[r.now] = r.at
		}
	}
	paths, to := slices.Sorted(maps.Keys(saved)), Files{Folders: found.Folders, Writing: &sync.Mutex{}}
	ids := make([]string, len(paths))
	for i, at := range paths {
		ids[i] = saved[at]
	}
	var wrong error
	if len(ids) > 0 {
		err = h.contents(ids, func(i int, content []byte) {
			if wrong != nil {
				return
			}
			var written, kept bool
			if written, kept, wrong = place(to, paths[i], content, changed[paths[i]]); written {
				done.Files++
			} else if kept {
				done.Kept = append(done.Kept, paths[i])
			}
		})
	}
	if err := errors.Join(err, wrong); err != nil {
		return done, err
	}
	// Versions that this computer has stay, and those that come back are not made to follow them.
	// Where some notes cannot be, the next version would take them for deleted, and saving it would
	// take them out of the branch.
	if _, err := h.git(nil, "merge-base", "--is-ancestor", done.Commit, main); err == nil {
		done.Versions = true // an earlier try got this far
	} else if done.Versions = whole && !h.any(); done.Versions {
		if _, err := h.git(nil, "update-ref", main, done.Commit); err != nil {
			return done, err
		}
		h.kept = nil // the next look reads them
	}
	// What brings them leaves them there.
	_, err = h.git(nil, "update-ref", "-d", shared.Fetched)
	return done, err
}

// place puts one note back, with the date that it was saved with. Kept says that there is another
// one, or something else such as a link.
func place(to Files, at string, content []byte, changed time.Time) (written, kept bool, err error) {
	if has, err := to.Read(at); !errors.Is(err, fs.ErrNotExist) {
		return false, err != nil || notes.PastID(has) != notes.PastID(content), nil
	}
	if err := to.Write(at, content, ""); err != nil {
		return false, false, err
	}
	folder, rest, _ := strings.Cut(at, "/")
	name := filepath.Join(to.Folders[folder].Path, filepath.FromSlash(path.Clean(rest)))
	if now := time.Now(); changed.After(now) { // whoever made the commit chose its date
		changed = now
	}
	return true, false, os.Chtimes(name, changed, changed)
}
