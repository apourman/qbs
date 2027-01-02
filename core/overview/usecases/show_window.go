package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// ShowWindowUseCase says which of qbs's own windows is installed, and whether it is older
// than the qbs of this computer.
type ShowWindowUseCase struct {
	window  overview.InstalledWindow
	version string
}

// NewShowWindowUseCase returns the use case over window, for the qbs that runs as version.
func NewShowWindowUseCase(window overview.InstalledWindow, version string) ShowWindowUseCase {
	return ShowWindowUseCase{window, version}
}

// ShownWindow is qbs's own window as Version and updates shows it.
type ShownWindow struct {
	// Here says that this computer has such a window at all, as WSL does, and Windows where
	// qbs is installed.
	Here bool
	overview.Window
	// Behind says that it is older than the qbs that runs, or than the one that waits.
	Behind bool
}

// Execute compares the window with the qbs that waits to take the place of this one too, whose
// version is "" when none does. It fails when Windows does not say what is installed.
func (u ShowWindowUseCase) Execute(waits string) (ShownWindow, error) {
	window, here, err := u.window.Read()
	return ShownWindow{here, window, window.Behind(u.version) || window.Behind(waits)}, err
}
