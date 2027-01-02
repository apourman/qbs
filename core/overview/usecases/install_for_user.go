package usecases

import (
	"errors"
	"fmt"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// InstallForUserUseCase installs this qbs on Linux for one user, with its icon, and opens it.
type InstallForUserUseCase struct{ installation overview.UserInstallation }

// NewInstallForUserUseCase returns the use case over installation.
func NewInstallForUserUseCase(installation overview.UserInstallation) InstallForUserUseCase {
	return InstallForUserUseCase{installation}
}

// InstallForUserInput is the folder of projects for one who has no icon yet, and whether qbs
// runs as root for somebody else.
type InstallForUserInput struct {
	Projects string
	BySudo   bool
}

// InstalledForUser is what was installed.
type InstalledForUser struct {
	// Program is the installed qbs, and OnPath says that a terminal finds it as qbs.
	Program string
	OnPath  bool
	// Projects is the folder that the icon opens, and Opened says that qbs was started on it.
	Projects string
	Opened   bool
}

// Execute installs qbs, or installs it again. The icon keeps the folder that it opened.
func (u InstallForUserUseCase) Execute(in InstallForUserInput) (InstalledForUser, error) {
	if in.BySudo {
		return InstalledForUser{}, errors.New("qbs installs for one user and needs no administrator: run it again without sudo")
	}
	done := InstalledForUser{Projects: in.Projects}
	folder, err := u.installation.Projects()
	if err != nil {
		return InstalledForUser{}, err
	}
	if folder != "" {
		done.Projects = folder
	}
	if done.Program, _, err = u.installation.Find(); err != nil {
		return InstalledForUser{}, err
	}
	if done.OnPath, err = u.installation.Put(); err != nil {
		return InstalledForUser{}, err
	}
	if err := u.installation.AddIcon(done.Projects); err != nil {
		return InstalledForUser{}, err
	}
	if done.Opened, err = u.installation.Open(done.Projects); err != nil {
		return done, fmt.Errorf("qbs is installed, but did not start: %w", err)
	}
	return done, nil
}
