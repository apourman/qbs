package usecases

import (
	"context"

	projects "github.com/apourman/qbs/qbs/projects/domain"
)

// SignInToGitHubUseCase signs the user in to GitHub on this computer.
type SignInToGitHubUseCase struct{ github projects.GitHubSignIn }

// NewSignInToGitHubUseCase returns the use case over github.
func NewSignInToGitHubUseCase(github projects.GitHubSignIn) SignInToGitHubUseCase {
	return SignInToGitHubUseCase{github}
}

// SignInToGitHubInput is how to reach the user meanwhile.
type SignInToGitHubInput struct {
	// Waiting ends when the user gives up.
	Waiting context.Context
	// ShowCode shows the code to type on GitHub.
	ShowCode func(code string)
}

// Execute shows no code to a user who is signed in already. It takes as long as the user
// does, and returns why they are not signed in, or "".
func (u SignInToGitHubUseCase) Execute(in SignInToGitHubInput) (refusal string) {
	if _, err := u.github.SignedIn(); err == nil {
		return ""
	}
	if err := u.github.SignIn(in.Waiting, in.ShowCode); err != nil {
		return err.Error()
	}
	return ""
}
