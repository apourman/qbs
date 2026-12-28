// Package domain holds the rules for updating qbs: which releases it accepts
// and what it downloads, and the interfaces the use case reaches them through.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"
)

// Checksums is the name of the release file that lists the others' SHA-256
// checksums.
const Checksums = "SHA256SUMS"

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

// CheckVersion refuses a version that cannot name a release. The version has no
// leading v.
func CheckVersion(version string) error {
	if version == "" || strings.ContainsAny(version, "/\\") {
		return fmt.Errorf("invalid release version %q", version)
	}
	return nil
}

// CheckChecksum refuses a file whose SHA-256 is not the one checksums, the
// contents of the release's Checksums file, lists for name.
func CheckChecksum(file, checksums []byte, name string) error {
	for _, line := range strings.Split(string(checksums), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || path.Base(fields[len(fields)-1]) != name {
			continue
		}
		digest := sha256.Sum256(file)
		if hex.EncodeToString(digest[:]) != strings.ToLower(fields[0]) {
			return fmt.Errorf("checksum mismatch for %s", name)
		}
		return nil
	}
	return fmt.Errorf("checksum for %s not found", name)
}
