package data

import (
	"os"
	"strings"

	overview "github.com/apourman/qbs/qbs/overview/domain"
)

// SavingNote returns the path of the note that the automatic save rewrites each
// time. Its first bold words say how the save went.
type SavingNote func() string

// Saved reads the note.
func (n SavingNote) Saved() (overview.Saved, bool) {
	path := n()
	info, err := os.Stat(path)
	if err != nil {
		return overview.Saved{}, false
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return overview.Saved{}, false
	}
	saved := overview.Saved{At: info.ModTime()}
	if strings.Contains(string(content), "**No problems.**") {
		return saved, true
	}
	_, problem, ok := strings.Cut(string(content), "**Needs attention.** ")
	saved.Problem, _, _ = strings.Cut(problem, "\n")
	return saved, ok
}
