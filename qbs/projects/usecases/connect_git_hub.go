package usecases

import (
	"context"
	"sync"

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// ConnectGitHubUseCase lets qbs use the user's GitHub account, signing them in first when
// they are not.
type ConnectGitHubUseCase struct {
	github   projects.GitHubSignIn
	settings projects.SettingsStore
}

// NewConnectGitHubUseCase returns the use case over github and settings.
func NewConnectGitHubUseCase(github projects.GitHubSignIn, settings projects.SettingsStore) ConnectGitHubUseCase {
	return ConnectGitHubUseCase{github, settings}
}

// ConnectGitHubInput is how to reach the user meanwhile.
type ConnectGitHubInput struct {
	// Waiting ends when the user gives up.
	Waiting context.Context
	// ShowCode shows the code to type on GitHub.
	ShowCode func(code string)
	// Changing is held while the settings change, and not while the user is waited for.
	Changing sync.Locker
}

// Execute shows no code to a user who is signed in already. It takes as long as the user
// does, and returns why they are not signed in, or "".
func (u ConnectGitHubUseCase) Execute(in ConnectGitHubInput) (refusal string, err error) {
	if _, err := u.github.SignedIn(); err != nil {
		if err := u.github.SignIn(in.Waiting, in.ShowCode); err != nil {
			return err.Error(), nil // the user can try again
		}
	}
	in.Changing.Lock()
	defer in.Changing.Unlock()
	settings, err := u.settings.Settings()
	if err != nil {
		return "", err
	}
	settings.NoGitHub = false
	return "", u.settings.Save(settings)
}
