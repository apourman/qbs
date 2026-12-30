package usecases

import (
	"errors"
	"fmt"

	overview "github.com/apourman/qbs/core/overview/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// InstallQbsUseCase installs this qbs on Windows for one user, with its window and its icon.
type InstallQbsUseCase struct {
	installation       overview.Installation
	releases           shared.Releases
	version, processor string
}

// NewInstallQbsUseCase returns the use case over installation, and over releases for the
// window that belongs to qbs version on processor.
func NewInstallQbsUseCase(installation overview.Installation, releases shared.Releases, version, processor string) InstallQbsUseCase {
	return InstallQbsUseCase{installation, releases, version, processor}
}

// IconChoice says which qbs the icon is to open where the other one has it: one in WSL for a
// qbs on Windows, and the other way round.
type IconChoice int

const (
	AskWhichQbs IconChoice = iota
	IconOpensThisQbs
	IconStays
)

// InstallQbsInput is the folder of projects that the icon opens, and the choice about it.
type InstallQbsInput struct {
	Projects string
	Icon     IconChoice
}

// InstalledQbs is what was installed.
type InstalledQbs struct {
	// WSL is the distribution whose qbs the icon opened, or "".
	WSL string
	// Asks says that nothing was done: the input has to say which of the two qbs the icon is
	// to open.
	Asks bool
	// Kept says that the icon still opens the qbs in WSL.
	Kept   bool
	Folder string
	// NoWindow says why qbs's own window was not installed, or is nil.
	NoWindow error
}

// Execute installs qbs. It changes nothing when the window is not what the release lists, or
// when the icon of a qbs in WSL is there and the input does not say what to do with it.
func (u InstallQbsUseCase) Execute(in InstallQbsInput) (InstalledQbs, error) {
	icon, _, err := u.installation.Icon()
	if err != nil {
		return InstalledQbs{}, err
	}
	done := InstalledQbs{WSL: icon.Distribution()}
	if done.WSL != "" && in.Icon == AskWhichQbs {
		done.Asks = true
		return done, nil
	}
	window, noWindow := overview.DownloadWindow(u.releases, u.version, u.processor)
	var wrong shared.ChecksumError
	if errors.As(noWindow, &wrong) {
		return InstalledQbs{}, fmt.Errorf("nothing was installed: %w", noWindow)
	}
	if done.Folder, err = u.installation.Put(); err != nil {
		return InstalledQbs{}, err
	}
	if noWindow == nil {
		noWindow = u.installation.PutWindow(window, u.version)
	}
	done.NoWindow = noWindow
	done.Kept = done.WSL != "" && in.Icon == IconStays
	switch {
	case done.Kept:
		return done, nil
	case noWindow == nil:
		return done, u.installation.AddWindowIcon(in.Projects)
	}
	return done, u.installation.AddBrowserIcon("app", "--from-icon", in.Projects)
}
