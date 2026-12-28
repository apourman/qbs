package domain

import "time"

// oldReport is how long after its report an automatic save counts as stopped.
const oldReport = 7 * 24 * time.Hour

// Saved is how the last automatic save of one folder of notes went.
type Saved struct {
	Folder string
	At     time.Time
	// Problem says what needs attention, or is "".
	Problem string
	// Current says that Folder is where the notes of new projects go.
	Current bool
	// Old says that the save may have stopped, since no report came for so long.
	Old bool
}

// OldAt reports whether the report is too old at now to say that the save still runs.
func (s Saved) OldAt(now time.Time) bool { return now.Sub(s.At) > oldReport }

// Saving knows about the automatic save. It returns one Saved for each folder of notes
// with a report, the current one first.
type Saving interface {
	Saved() []Saved
}
