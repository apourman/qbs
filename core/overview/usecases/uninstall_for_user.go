package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// UninstallForUserUseCase takes away the qbs that was installed on Linux for one user.
type UninstallForUserUseCase struct{ installation overview.UserInstallation }

// NewUninstallForUserUseCase returns the use case over installation.
func NewUninstallForUserUseCase(installation overview.UserInstallation) UninstallForUserUseCase {
	return UninstallForUserUseCase{installation}
}

// Execute takes qbs away, but leaves projects and notes. It touches nothing where qbs was
// put by other means.
func (u UninstallForUserUseCase) Execute() (UninstalledQbs, error) {
	_, installed, err := u.installation.Find()
	if err != nil || !installed {
		return UninstalledQbs{Linux: true}, err
	}
	// Read before the settings and the icon that name them go.
	projects, err := u.installation.Projects()
	if err != nil {
		return UninstalledQbs{}, err
	}
	done := UninstalledQbs{Installed: true, Linux: true, Projects: projects, Notes: u.installation.Notes()}
	return done, u.installation.Remove()
}
