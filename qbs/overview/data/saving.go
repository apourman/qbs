package data

import (
	"os"
	"strings"

	overview "github.com/apourman/qbs/qbs/overview/domain"
)

// SavingNote is the note at this path that the automatic save rewrites each
// time. Its first bold words say how the save went.
type SavingNote string

// Saved reads the note.
func (n SavingNote) Saved() (overview.Saved, bool) {
	info, err := os.Stat(string(n))
	if err != nil {
		return overview.Saved{}, false
	}
	content, err := os.ReadFile(string(n))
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
