package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// DisconnectGitHubUseCase makes qbs stop using the user's GitHub account.
type DisconnectGitHubUseCase struct{ settings projects.SettingsStore }

// NewDisconnectGitHubUseCase returns the use case over settings.
func NewDisconnectGitHubUseCase(settings projects.SettingsStore) DisconnectGitHubUseCase {
	return DisconnectGitHubUseCase{settings}
}

// Execute leaves the sign-in as it is, since other programs use it too.
func (u DisconnectGitHubUseCase) Execute() error {
	settings, err := u.settings.Settings()
	if err != nil {
		return err
	}
	settings.NoGitHub = true
	return u.settings.Save(settings)
}
