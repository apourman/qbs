package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// UninstallQbsUseCase takes away the qbs that was installed on Windows for one user.
type UninstallQbsUseCase struct{ installation overview.Installation }

// NewUninstallQbsUseCase returns the use case over installation.
func NewUninstallQbsUseCase(installation overview.Installation) UninstallQbsUseCase {
	return UninstallQbsUseCase{installation}
}

// UninstalledQbs is what was taken away.
type UninstalledQbs struct {
	// Installed is false when there was nothing to take away.
	Installed bool
	// Icon says that the icon of the Start menu was taken too.
	Icon bool
	// WSL is the distribution whose qbs the icon opens, which therefore stays, or "".
	WSL string
	// Projects is the folder that the icon opened, or "" when qbs does not know it, and Notes
	// that of the notes. Both stay.
	Projects, Notes string
}

// Execute takes qbs away, but leaves projects and notes, and an icon that does not start the
// installed qbs.
func (u UninstallQbsUseCase) Execute() (UninstalledQbs, error) {
	folder, installed, err := u.installation.Find()
	if err != nil {
		return UninstalledQbs{}, err
	}
	icon, found, err := u.installation.Icon()
	if err != nil {
		return UninstalledQbs{}, err
	}
	ours := found && icon.Starts(folder)
	if !installed && !ours {
		return UninstalledQbs{}, nil
	}
	// Read before the settings that name it go.
	notes, err := u.installation.Notes()
	if err != nil {
		return UninstalledQbs{}, err
	}
	done := UninstalledQbs{Installed: true, Icon: ours, WSL: icon.Distribution(), Projects: icon.Projects(), Notes: notes}
	return done, u.installation.Remove(ours)
}
