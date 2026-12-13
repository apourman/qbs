// Package usecases holds the self-update port the data layer implements.
package usecases

// Updater installs release version, or the latest release when version is
// empty, over the running executable and returns the version installed.
type Updater func(version string) (string, error)
