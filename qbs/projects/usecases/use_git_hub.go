package usecases

import projects "github.com/apourman/qbs/qbs/projects/domain"

// UseGitHubUseCase keeps whether qbs uses the user's GitHub account.
type UseGitHubUseCase struct{ settings projects.SettingsStore }

// NewUseGitHubUseCase returns the use case over settings.
func NewUseGitHubUseCase(settings projects.SettingsStore) UseGitHubUseCase {
	return UseGitHubUseCase{settings}
}

// Execute leaves the sign-in as it is, since other programs use it too.
func (u UseGitHubUseCase) Execute(use bool) error {
	settings, err := u.settings.Settings()
	if err != nil {
		return err
	}
	settings.NoGitHub = !use
	return u.settings.Save(settings)
}
