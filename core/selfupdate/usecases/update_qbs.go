// Package usecases holds the self-update use cases: replacing the running qbs with a
// release, and having that one finish the update.
package usecases

import (
	"strings"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// UpdateQbsUseCase installs a release over the running executable.
type UpdateQbsUseCase struct {
	releases   selfupdate.Releases
	executable selfupdate.Executable
	running    string
}

// NewUpdateQbsUseCase returns the use case over releases and executable, which runs as
// version running.
func NewUpdateQbsUseCase(releases selfupdate.Releases, executable selfupdate.Executable, running string) UpdateQbsUseCase {
	return UpdateQbsUseCase{releases, executable, running}
}

// UpdatedQbs is the qbs that is installed now.
type UpdatedQbs struct {
	Version string
	// Replaced says that it was installed just now, and not the latest already.
	Replaced bool
}

// Execute installs release version, with or without its leading v. When version is empty it
// installs the latest release, unless that one runs already. It replaces nothing unless the
// download matches the release's checksum and starts.
func (u UpdateQbsUseCase) Execute(version string) (UpdatedQbs, error) {
	platform := u.executable.Platform()
	if err := platform.CheckSupported(); err != nil {
		return UpdatedQbs{}, err
	}
	version = strings.TrimPrefix(version, "v")
	if version == "" {
		latest, _, err := u.releases.Latest()
		if err != nil {
			return UpdatedQbs{}, err
		}
		version = strings.TrimPrefix(latest, "v")
		if version == u.running {
			return UpdatedQbs{Version: version}, nil
		}
	}
	archive, err := shared.DownloadChecked(u.releases, version, platform.ArchiveName(version))
	if err != nil {
		return UpdatedQbs{}, err
	}
	if err := u.executable.Replace(archive); err != nil {
		return UpdatedQbs{}, err
	}
	return UpdatedQbs{version, true}, nil
}
