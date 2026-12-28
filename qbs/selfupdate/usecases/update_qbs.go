// Package usecases holds the self-update use case: replacing the running qbs
// with a release.
package usecases

import (
	"strings"

	selfupdate "github.com/apourman/qbs/qbs/selfupdate/domain"
)

// UpdateQbsUseCase installs a release over the running executable.
type UpdateQbsUseCase struct {
	releases   selfupdate.Releases
	executable selfupdate.Executable
}

// NewUpdateQbsUseCase returns the use case over releases and executable.
func NewUpdateQbsUseCase(releases selfupdate.Releases, executable selfupdate.Executable) UpdateQbsUseCase {
	return UpdateQbsUseCase{releases, executable}
}

// Execute installs release version, with or without its leading v, or the
// latest release when version is empty. It returns the version installed, and
// replaces nothing unless the download matches the release's checksum.
func (u UpdateQbsUseCase) Execute(version string) (string, error) {
	platform := u.executable.Platform()
	if err := platform.CheckSupported(); err != nil {
		return "", err
	}
	version = strings.TrimPrefix(version, "v")
	if version == "" {
		latest, err := u.releases.Latest()
		if err != nil {
			return "", err
		}
		version = strings.TrimPrefix(latest, "v")
	}
	if err := selfupdate.CheckVersion(version); err != nil {
		return "", err
	}
	name := platform.ArchiveName(version)
	archive, err := u.releases.Download(version, name)
	if err != nil {
		return "", err
	}
	checksums, err := u.releases.Download(version, selfupdate.Checksums)
	if err != nil {
		return "", err
	}
	if err := selfupdate.CheckChecksum(archive, checksums, name); err != nil {
		return "", err
	}
	if err := u.executable.Replace(archive); err != nil {
		return "", err
	}
	return version, nil
}
