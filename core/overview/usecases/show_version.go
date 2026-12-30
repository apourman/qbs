package usecases

import (
	overview "github.com/apourman/qbs/core/overview/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ShowVersionUseCase says which qbs runs, and whether an update waits for it to start again.
type ShowVersionUseCase struct {
	program overview.Program
	version string
}

// NewShowVersionUseCase returns the use case over program, which runs as version.
func NewShowVersionUseCase(program overview.Program, version string) ShowVersionUseCase {
	return ShowVersionUseCase{program, version}
}

// Execute returns the version of running, which is this qbs, and that of a file that took
// its place since it started. By the same rule the icon replaces running.
func (u ShowVersionUseCase) Execute(running overview.Running) overview.Version {
	shown := overview.Version{Running: u.version, Released: shared.Released(u.version)}
	if running.Outdated(u.program.Built()) {
		// One that does not say its version does not start either, so nothing waits yet.
		shown.Installed, _ = u.program.Version()
	}
	return shown
}
