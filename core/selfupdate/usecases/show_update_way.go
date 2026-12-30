package usecases

import (
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ShowUpdateWayUseCase says how the user updates the qbs that runs.
type ShowUpdateWayUseCase struct {
	executable selfupdate.Executable
	running    string
}

// NewShowUpdateWayUseCase returns the use case over executable, which runs as version
// running.
func NewShowUpdateWayUseCase(executable selfupdate.Executable, running string) ShowUpdateWayUseCase {
	return ShowUpdateWayUseCase{executable, running}
}

// Execute offers no button to a user who runs qbs with sudo, since the other parts are then
// not theirs to update.
func (u ShowUpdateWayUseCase) Execute() selfupdate.Way {
	switch {
	case !shared.Released(u.running) || u.executable.Platform().CheckSupported() != nil:
		return selfupdate.ByHand
	case u.executable.BySudo() || !u.executable.Replaceable():
		return selfupdate.WithSudo
	}
	return selfupdate.ByButton
}
