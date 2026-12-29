package domain

import "time"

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

// Released reports whether version is that of a release.
func Released(version string) bool { return release.MatchString(version) }
