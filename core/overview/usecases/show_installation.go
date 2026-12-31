package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// ShowInstallationUseCase says what installing qbs on Windows, or taking it away, would be
// about.
type ShowInstallationUseCase struct{ installation overview.Installation }

// NewShowInstallationUseCase returns the use case over installation.
func NewShowInstallationUseCase(installation overview.Installation) ShowInstallationUseCase {
	return ShowInstallationUseCase{installation}
}

// ShowInstallationInput is the folder of projects for one who has no icon yet.
type ShowInstallationInput struct{ Projects string }

// ShownInstallation is where things are, or will be.
type ShownInstallation struct {
	// Folder is where qbs goes, and Installed says that it is there.
	Folder    string
	Installed bool
	// Projects is the folder that the icon opens, or will, and Notes that of the notes.
	Projects, Notes string
}

// Execute changes nothing.
func (u ShowInstallationUseCase) Execute(in ShowInstallationInput) (ShownInstallation, error) {
	shown := ShownInstallation{Projects: in.Projects}
	var err error
	if shown.Folder, shown.Installed, err = u.installation.Find(); err != nil {
		return ShownInstallation{}, err
	}
	icon, _, err := u.installation.Icon()
	if err != nil {
		return ShownInstallation{}, err
	}
	if folder := icon.Projects(); folder != "" {
		shown.Projects = folder
	}
	shown.Notes, err = u.installation.Notes()
	return shown, err
}
