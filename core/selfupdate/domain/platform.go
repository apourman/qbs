// Package domain holds the rules for updating qbs: how the user can and what it downloads, and
// the interfaces the use case reaches them through.
package domain

import "fmt"

// Platform is what an executable was built for, as Go names it.
type Platform struct{ OS, Arch string }

// ArchiveName is the release file that holds qbs version for the platform.
func (p Platform) ArchiveName(version string) string {
	kind := "tar.gz"
	if p.OS == "windows" {
		kind = "zip"
	}
	return fmt.Sprintf("qbs_%s_%s_%s.%s", version, p.OS, p.Arch, kind)
}

// HasSudo reports whether sudo lets a user replace a qbs that is not theirs.
func (p Platform) HasSudo() bool { return p.OS != "windows" }
