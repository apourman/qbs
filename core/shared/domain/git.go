package domain

// GitState is how the Git that qbs runs stands on this computer.
type GitState struct {
	// Missing says that there is none.
	Missing bool
	// Brought is the version of the one in use when qbs brought it, or "".
	Brought string
	// Newer says that this qbs would bring another one than that.
	Newer bool
	// Download is how many bytes qbs fetches to bring one, or 0 when it has none for this computer.
	Download int64
}
