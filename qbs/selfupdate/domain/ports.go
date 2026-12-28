package domain

// Releases reaches the published qbs releases.
type Releases interface {
	// Latest returns the tag of the latest release, such as v1.2.3.
	Latest() (string, error)
	// Download returns the file called name from release version, which has no
	// leading v.
	Download(version, name string) ([]byte, error)
}

// Executable is the installed qbs that is running.
type Executable interface {
	Platform() Platform
	// Replace puts the qbs in a release archive in its place, with the same
	// permissions. When it fails, the installed one is unchanged.
	Replace(archive []byte) error
}
