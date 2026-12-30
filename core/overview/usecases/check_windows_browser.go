package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// CheckWindowsBrowserUseCase checks whether a browser in Windows can use the app.
type CheckWindowsBrowserUseCase struct{ networking overview.Networking }

// NewCheckWindowsBrowserUseCase returns the use case over networking.
func NewCheckWindowsBrowserUseCase(networking overview.Networking) CheckWindowsBrowserUseCase {
	return CheckWindowsBrowserUseCase{networking}
}

// Execute returns WSL's networking mode, and whether every browser in Windows is refused
// in it.
func (u CheckWindowsBrowserUseCase) Execute() (mode overview.NetworkingMode, refused bool) {
	mode, err := u.networking.Mode()
	return mode, err == nil && mode.RefusesWindows()
}
