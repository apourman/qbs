package usecases

import (
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ShowCheckUseCase says what the last check for updates found. It asks nothing of GitHub.
type ShowCheckUseCase struct {
	checks  selfupdate.Checks
	running string
}

// NewShowCheckUseCase returns the use case over checks, for the qbs that runs as version
// running.
func NewShowCheckUseCase(checks selfupdate.Checks, running string) ShowCheckUseCase {
	return ShowCheckUseCase{checks, running}
}

// ShownCheck is the last check beside the qbs that runs.
type ShownCheck struct {
	selfupdate.Check
	// Newer says that Latest is newer than the qbs that runs, so it can be installed.
	Newer bool
}

// Execute returns the zero ShownCheck when the user never checked. An answer that cannot be
// read is as good as none, since the next check writes it anew.
func (u ShowCheckUseCase) Execute() ShownCheck {
	check, err := u.checks.Kept()
	if err != nil || !shared.Released(check.Latest) {
		return ShownCheck{}
	}
	return ShownCheck{check, check.Newer(u.running)}
}
