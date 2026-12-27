package domain

import "time"

// Saved is how the last automatic save of the notes went.
type Saved struct {
	At time.Time
	// Problem says what needs attention, or is "".
	Problem string
}

// Saving knows about the automatic save. It returns false when there is none.
type Saving interface {
	Saved() (Saved, bool)
}
