package domain

import (
	"fmt"
	"regexp"
)

// release is the version of a qbs that came with a release, unlike one built between two.
var release = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// WindowFile returns the release file with qbs's own window that belongs to qbs version,
// for a processor as Go names it.
func WindowFile(version, processor string) (string, error) {
	if !release.MatchString(version) {
		return "", fmt.Errorf("it comes with a release of qbs, and this one, %s, is not from a release", version)
	}
	return fmt.Sprintf("qbs-window_%s_windows_%s.exe", version, processor), nil
}
