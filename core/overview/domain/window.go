package domain

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// release is the version of a qbs that came with a release, unlike one built between two.
var release = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// WindowFile returns the release file with qbs's own window that belongs to qbs version,
// for a processor as Go names it.
func WindowFile(version, processor string) (string, error) {
	if !Released(version) {
		return "", fmt.Errorf("it comes with a release of qbs, and this one, %s, is not from a release", version)
	}
	return fmt.Sprintf("qbs-window_%s_windows_%s.exe", version, processor), nil
}

// DownloadWindow returns qbs's own window of release version, for a processor as Go names
// it, once it matches the checksum that the release lists for it.
func DownloadWindow(releases shared.Releases, version, processor string) ([]byte, error) {
	file, err := WindowFile(version, processor)
	if err != nil {
		return nil, err
	}
	return shared.DownloadChecked(releases, version, file)
}

// Window is qbs's own window, as it is installed on this computer.
type Window struct {
	Installed bool
	// Version is that of the release it came from, or "" when qbs wrote none down for the
	// file that is there.
	Version string
}

// Behind reports whether w is older than the qbs of version, which runs. One that qbs wrote
// no version down for is. A newer one works with it, since two Ubuntus can share one. A qbs
// that is not from a release compares nothing.
func (w Window) Behind(version string) bool {
	return w.Installed && Released(version) && (!Released(w.Version) || slices.Compare(numbers(w.Version), numbers(version)) < 0)
}

// numbers are those of a release's version.
func numbers(version string) (all []int) {
	for _, part := range strings.Split(version, ".") {
		n, _ := strconv.Atoi(part) // Released saw that it is one
		all = append(all, n)
	}
	return all
}

// InstalledWindow reads which of qbs's own windows is installed.
type InstalledWindow interface {
	// Read returns the window of this computer, and false where there is no such window:
	// anywhere but in WSL.
	Read() (window Window, here bool, err error)
}
