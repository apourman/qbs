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

// Execute says which way fits the installed qbs and who runs it.
func (u ShowUpdateWayUseCase) Execute() selfupdate.Way {
	supported := u.executable.Platform().CheckSupported() == nil
	return selfupdate.WayOf(shared.Released(u.running), supported, u.executable.BySudo(), u.executable.Replaceable())
}
