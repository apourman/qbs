package domain

import shared "github.com/apourman/qbs/core/shared/domain"

// Releases reaches the published qbs releases, and knows which is the latest.
type Releases interface {
	shared.Releases
	// Latest returns the tag of the latest release, such as v1.2.3.
	Latest() (string, error)
}

// Executable is the installed qbs that is running.
type Executable interface {
	Platform() Platform
	// Replace puts the qbs in a release archive in its place, with the same
	// permissions. When it fails, the installed one is unchanged.
	Replace(archive []byte) error
}
