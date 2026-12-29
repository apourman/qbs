package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// DisconnectForgejoUseCase makes qbs forget the token of the user's Forgejo.
type DisconnectForgejoUseCase struct{ signIn projects.SignIn }

// NewDisconnectForgejoUseCase returns the use case over signIn.
func NewDisconnectForgejoUseCase(signIn projects.SignIn) DisconnectForgejoUseCase {
	return DisconnectForgejoUseCase{signIn}
}

// Execute leaves everything on Forgejo as it is.
func (u DisconnectForgejoUseCase) Execute() error { return u.signIn.Forget() }
