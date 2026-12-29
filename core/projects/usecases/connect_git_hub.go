package usecases

import (
	"context"
	"errors"
	"sync"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// ConnectGitHubUseCase lets qbs use the user's GitHub account, signing them in first when
// they are not.
type ConnectGitHubUseCase struct {
	github   projects.GitHubSignIn
	settings projects.SettingsStore
	// changing is held while the settings change, and not while the user is waited for.
	changing sync.Locker
}

// NewConnectGitHubUseCase returns the use case over github and settings, which only the
// holder of changing changes.
func NewConnectGitHubUseCase(github projects.GitHubSignIn, settings projects.SettingsStore, changing sync.Locker) ConnectGitHubUseCase {
	return ConnectGitHubUseCase{github, settings, changing}
}

// ConnectGitHubInput is how to reach the user meanwhile.
type ConnectGitHubInput struct {
	// Waiting ends when the user gives up.
	Waiting context.Context
	// ShowCode shows the code to type on GitHub.
	ShowCode func(code string)
}

// Execute shows a code only when that helps, so not to a user who is signed in already. It
// takes as long as the user does, and returns why it did not connect, or "".
func (u ConnectGitHubUseCase) Execute(in ConnectGitHubInput) (refusal string, err error) {
	_, err = u.github.SignedIn()
	var nobody projects.NotConnected
	var ended projects.NeedsToken
	if errors.As(err, &nobody) || errors.As(err, &ended) {
		err = u.github.SignIn(in.Waiting, in.ShowCode)
	}
	if err != nil {
		return err.Error(), nil // the user can try again
	}
	u.changing.Lock()
	defer u.changing.Unlock()
	if err := in.Waiting.Err(); err != nil { // the user gave up meanwhile
		return err.Error(), nil
	}
	settings, err := u.settings.Settings()
	if err != nil {
		return "", err
	}
	settings.NoGitHub = false
	return "", u.settings.Save(settings)
}
