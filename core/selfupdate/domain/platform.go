// Package domain holds the rules for updating qbs: where it can and what it downloads, and
// the interfaces the use case reaches them through.
package domain

import (
	"errors"
	"fmt"
)

// Platform is what an executable was built for, as Go names it.
type Platform struct{ OS, Arch string }

// CheckSupported refuses a platform qbs cannot update itself on.
func (p Platform) CheckSupported() error {
	if p.OS == "windows" {
		return errors.New("self-update is not supported on Windows yet; download the new release from GitHub")
	}
	return nil
}

// ArchiveName is the release file that holds qbs version for the platform.
func (p Platform) ArchiveName(version string) string {
	return fmt.Sprintf("qbs_%s_%s_%s.tar.gz", version, p.OS, p.Arch)
}
