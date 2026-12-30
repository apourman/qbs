package data

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	overview "github.com/apourman/qbs/core/overview/domain"
	names "github.com/apourman/qbs/core/shared/domain"
)

// SavingNotes returns the folders where an automatic save may keep the note it rewrites
// each time: current, the folder new projects' notes go to, or "" when that is unknown,
// and others.
type SavingNotes func() (current string, others []string)

// Saved reads each folder's note once, also where two names lead to the same folder.
func (n SavingNotes) Saved() []overview.Saved {
	current, others := n()
	var all []overview.Saved
	var read []fs.FileInfo
	for _, folder := range append([]string{current}, others...) {
		if !filepath.IsAbs(folder) {
			continue // or it would be looked for where qbs was started
		}
		path := filepath.Join(folder, names.SavingReport)
		info, err := os.Stat(path)
		// Reading anything but a file, such as a pipe, could hold up the whole page.
		if err != nil || !info.Mode().IsRegular() || slices.ContainsFunc(read, func(other fs.FileInfo) bool { return os.SameFile(info, other) }) {
			continue
		}
		read = append(read, info)
		if saved, ok := report(path); ok {
			saved.Folder, saved.At, saved.Current = folder, info.ModTime(), folder == current
			all = append(all, saved)
		}
	}
	return all
}

// report reads how a save went from the first bold words of its note.
func report(path string) (overview.Saved, bool) {
	content, err := os.ReadFile(path)
	if err != nil {
		return overview.Saved{}, false
	}
	if strings.Contains(string(content), "**No problems.**") {
		return overview.Saved{}, true
	}
	_, problem, ok := strings.Cut(string(content), "**Needs attention.** ")
	var saved overview.Saved
	saved.Problem, _, _ = strings.Cut(problem, "\n")
	return saved, ok
}
