package usecases

import (
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ShowCheckUseCase says what the last check for updates found. It asks nothing of GitHub.
type ShowCheckUseCase struct {
	checks     selfupdate.Checks
	executable selfupdate.Executable
	running    string
}

// NewShowCheckUseCase returns the use case over checks, for the qbs that runs as version
// running from executable.
func NewShowCheckUseCase(checks selfupdate.Checks, executable selfupdate.Executable, running string) ShowCheckUseCase {
	return ShowCheckUseCase{checks, executable, running}
}

// ShownCheck is the last check beside the qbs that runs.
type ShownCheck struct {
	selfupdate.Check
	// Newer says that Latest is newer than the qbs that runs and than the installed one, so
	// it can be installed.
	Newer bool
}

// Execute returns the zero ShownCheck when the user never checked. An answer that cannot be
// read is as good as none, since the next check writes it anew.
func (u ShowCheckUseCase) Execute() ShownCheck {
	check, err := u.checks.Kept()
	if err != nil || !shared.Released(check.Latest) {
		return ShownCheck{}
	}
	newer := check.Newer(u.running)
	if newer { // an update in a terminal may have gone further since
		if installed, err := u.executable.Installed(); err == nil {
			newer = check.Newer(installed)
		}
	}
	return ShownCheck{check, newer}
}
