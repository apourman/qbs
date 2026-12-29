package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// ShowMessageUseCase shows a message to someone who has no terminal.
type ShowMessageUseCase struct{ desktop overview.Desktop }

// NewShowMessageUseCase returns the use case over desktop.
func NewShowMessageUseCase(desktop overview.Desktop) ShowMessageUseCase {
	return ShowMessageUseCase{desktop}
}

// Execute returns once the message is closed.
func (u ShowMessageUseCase) Execute(message string) error { return u.desktop.Tell(message) }
