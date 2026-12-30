package usecases

import (
	"context"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// UseOwnForgejoUseCase has qbs work with a Forgejo of the user's own.
type UseOwnForgejoUseCase struct {
	connectForgejo ConnectForgejo
	restForgejo    RestForgejo
}

// NewUseOwnForgejoUseCase returns the use case over the use cases it runs.
func NewUseOwnForgejoUseCase(connectForgejo ConnectForgejo, restForgejo RestForgejo) UseOwnForgejoUseCase {
	return UseOwnForgejoUseCase{connectForgejo, restForgejo}
}

// Execute stops the one that comes with qbs once login works, so that nobody has two. It
// returns why login was refused, or "".
func (u UseOwnForgejoUseCase) Execute(login projects.Login) (refusal string, err error) {
	if refusal, err := u.connectForgejo.Execute(login); refusal != "" || err != nil {
		return refusal, err
	}
	return "", u.restForgejo.Execute(context.Background())
}
