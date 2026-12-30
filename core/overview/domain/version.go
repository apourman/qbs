package domain

import (
	"time"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Program is the file this qbs was started from. An update puts a newer one in its place,
// which runs only once qbs starts again.
type Program interface {
	// Built returns when that file last changed.
	Built() time.Time
	// Version asks the file which version it is.
	Version() (string, error)
}

// Version is which qbs runs, and which one waits to take its place.
type Version struct {
	Running string
	// Released says that it came with a release, unlike one built between two.
	Released bool
	// Installed is the version whose file took the place of the running one, or "".
	Installed string
}

// Succeeds reports whether the installed one can take the place of the running one, which an
// older one may know nothing of.
func (v Version) Succeeds() bool {
	return v.Released && shared.Released(v.Installed) && shared.Older(v.Running, v.Installed)
}
