package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// ConnectForgejoUseCase connects qbs to the user's Forgejo.
type ConnectForgejoUseCase struct{ signIn projects.SignIn }

// NewConnectForgejoUseCase returns the use case over signIn.
func NewConnectForgejoUseCase(signIn projects.SignIn) ConnectForgejoUseCase {
	return ConnectForgejoUseCase{signIn}
}

// Execute keeps login once it works. Until then what was kept before stays. It returns
// why login was refused, or "".
func (u ConnectForgejoUseCase) Execute(login projects.Login) (refusal string, err error) {
	login = login.Tidy()
	if refusal := login.Refusal(); refusal != "" {
		return refusal, nil
	}
	if err := u.signIn.Try(login); err != nil {
		return err.Error(), nil // the user can correct it
	}
	return "", u.signIn.Save(login)
}
