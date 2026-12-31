// Package domain holds what features share about qbs's own releases: the interface they are
// reached through, and the check on what comes from one.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"strings"
)

// Checksums is the name of the release file that lists the others' SHA-256
// checksums.
const Checksums = "SHA256SUMS"

// Releases reaches the published qbs releases.
type Releases interface {
	// Download returns the file called name from release version, which has no
	// leading v.
	Download(version, name string) ([]byte, error)
}

// Unreachable says that GitHub gave no answer, as when this computer is offline.
type Unreachable struct{ Err error }

func (e Unreachable) Error() string { return e.Err.Error() }

func (e Unreachable) Unwrap() error { return e.Err }

// TurnedAway says that GitHub answered with a status in place of what it was asked for.
type TurnedAway string

func (e TurnedAway) Error() string { return "GitHub returned " + string(e) }

// TakenForVirus says that Windows takes a downloaded program for a virus or for unwanted software:
// it opens and starts it for nobody, or took it away.
type TakenForVirus struct{ Err error }

func (e TakenForVirus) Error() string { return "Windows took it for a virus" }

func (e TakenForVirus) Unwrap() error { return e.Err }

// CheckVersion refuses a version that cannot name a release. The version has no
// leading v.
func CheckVersion(version string) error {
	if version == "" || strings.ContainsAny(version, "/\\") {
		return fmt.Errorf("invalid release version %q", version)
	}
	return nil
}

// ChecksumError says that a file is not the one its release lists.
type ChecksumError string

func (e ChecksumError) Error() string { return string(e) }

// CheckChecksum refuses, with a ChecksumError, a file whose SHA-256 is not the one checksums, the
// contents of the release's Checksums file, lists for name.
func CheckChecksum(file, checksums []byte, name string) error {
	for _, line := range strings.Split(string(checksums), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || path.Base(fields[len(fields)-1]) != name {
			continue
		}
		digest := sha256.Sum256(file)
		if hex.EncodeToString(digest[:]) != strings.ToLower(fields[0]) {
			return ChecksumError("checksum mismatch for " + name)
		}
		return nil
	}
	return ChecksumError("checksum for " + name + " not found")
}

// DownloadChecked returns the file called name of release version, once it matches the
// checksum that the release lists for it.
func DownloadChecked(releases Releases, version, name string) ([]byte, error) {
	if err := CheckVersion(version); err != nil {
		return nil, err
	}
	file, err := releases.Download(version, name)
	if err != nil {
		return nil, err
	}
	checksums, err := releases.Download(version, Checksums)
	if err != nil {
		return nil, err
	}
	if err := CheckChecksum(file, checksums, name); err != nil {
		return nil, err
	}
	return file, nil
}
