package usecases

import selfupdate "github.com/apourman/qbs/core/selfupdate/domain"

// HandOverUpdateUseCase has the installed qbs update the other parts, since what they are
// updated to is inside it.
type HandOverUpdateUseCase struct{ executable selfupdate.Executable }

// NewHandOverUpdateUseCase returns the use case over executable.
func NewHandOverUpdateUseCase(executable selfupdate.Executable) HandOverUpdateUseCase {
	return HandOverUpdateUseCase{executable}
}

// HandedOver is what came of it.
type HandedOver struct {
	// Lines says what happened to each part, one a line.
	Lines  string
	Finish selfupdate.Finish
}

// Execute starts nothing for a user who runs qbs with sudo. Report hears what is being done,
// such as "updating the skills".
func (u HandOverUpdateUseCase) Execute(report func(doing string)) HandedOver {
	if u.executable.BySudo() {
		return HandedOver{Finish: selfupdate.NotAsRoot}
	}
	lines, status := u.executable.Finish(report)
	// Whatever the status: a scanner may take the new one once it has finished.
	if u.executable.PutBack() {
		return HandedOver{Finish: selfupdate.PutBack}
	}
	return HandedOver{lines, selfupdate.FinishOf(status)}
}
