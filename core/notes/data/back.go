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
func (h *Histories) PutBack(name string, over bool, bring func(string) (string, error)) (notes.PutBack, error) {
	history, err := h.Loose()
	if name != "" {
		history, err = h.Of(name)
	}
	if err != nil {
		return notes.PutBack{}, err
	}
	return history.putBack(over, bring)
}

func (h *History) putBack(over bool, bring func(string) (string, error)) (done notes.PutBack, err error) {
	h.mu.Lock() // no version is made of half of them
	defer h.mu.Unlock()
	if err := h.learn(); err != nil {
		return done, err
	}
	if done.Commit, err = bring(h.repository); err != nil {
		return done, err
	}
	saved, err := h.tree(done.Commit)
	if err != nil {
		return done, err
	}
	found, err := h.find()
	if err != nil {
		return done, err
	}
	// Somebody else can have changed what is saved. Only what qbs keeps versions of comes back.
	kinds := append(slices.Clone(shared.NoteFolders), shared.Memory)
	if h.owner.Loose {
		kinds = []string{notes.Loose}
	}
	maps.DeleteFunc(saved, func(at, _ string) bool {
		parts := strings.Split(at, "/")
		return !fs.ValidPath(at) || len(parts) < 2 || !slices.Contains(kinds, parts[0]) || !h.mine(at) ||
			slices.ContainsFunc(parts, func(part string) bool { return !shared.Keepable(part) })
	})
	if runtime.GOOS == "windows" {
		done.Unfit = shared.Unfit(slices.Sorted(maps.Keys(saved)))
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
			if written, kept, wrong = place(to, paths[i], content, changed[paths[i]], over); written {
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
	if done.Versions = over || !h.any(); done.Versions {
		if _, err := h.git(nil, "update-ref", main, done.Commit); err != nil {
			return done, err
		}
		h.kept = nil // the next look reads them
	}
	// What brings them leaves them there.
	_, err = h.git(nil, "update-ref", "-d", "refs/qbs/back")
	return done, err
}

// place puts one note back, with the date that it was saved with.
func place(to Files, at string, content []byte, changed time.Time, over bool) (written, kept bool, err error) {
	version := ""
	switch has, err := to.Read(at); {
	case err == nil && notes.PastID(has) == notes.PastID(content):
		return false, false, nil
	case err == nil && over:
		version = notes.Version(has)
	case errors.Is(err, fs.ErrNotExist):
	default: // it is another one, or something that qbs does not write over, such as a link
		return false, true, nil
	}
	if err := to.Write(at, content, version); err != nil {
		return false, false, err
	}
	folder, rest, _ := strings.Cut(at, "/")
	name := filepath.Join(to.Folders[folder].Path, filepath.FromSlash(path.Clean(rest)))
	return true, false, os.Chtimes(name, changed, changed)
}
