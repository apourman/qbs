package usecases

import (
	overview "github.com/apourman/qbs/core/overview/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// UpdateWindowUseCase replaces qbs's own window with that of the qbs that runs, where an
// older one is installed. It leaves the icon as it is.
type UpdateWindowUseCase struct {
	window   overview.InstalledWindow
	desktop  overview.Desktop
	releases shared.Releases
	version  string
}

// NewUpdateWindowUseCase returns the use case over window, which desktop replaces with the
// one releases has for qbs version.
func NewUpdateWindowUseCase(window overview.InstalledWindow, desktop overview.Desktop, releases shared.Releases, version string) UpdateWindowUseCase {
	return UpdateWindowUseCase{window, desktop, releases, version}
}

// Execute says whether a window is installed, and whether it was older, and so was to be
// replaced. A qbs that is not from a release compares none, and where Windows does not say
// what is installed, none is taken to be. It calls begin before it replaces one.
func (u UpdateWindowUseCase) Execute(begin func()) (shared.Part, error) {
	if !shared.Released(u.version) {
		return shared.Part{}, nil
	}
	window, _, err := u.window.Read()
	part := shared.Part{Installed: window.Installed, Behind: window.Behind(u.version)}
	if err != nil && !window.Installed {
		return part, nil
	}
	if err != nil || !part.Behind {
		return part, err
	}
	begin()
	processor, _ := u.desktop.OwnWindowRuns()
	program, err := overview.DownloadWindow(u.releases, u.version, processor)
	if err != nil {
		return part, err
	}
	return part, u.desktop.ReplaceWindow(program, u.version)
}
