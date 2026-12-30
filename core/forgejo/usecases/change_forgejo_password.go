package usecases

import (
	"context"

	"github.com/apourman/qbs/core/forgejo/domain"
)

// ChangeForgejoPasswordUseCase gives the account another password.
type ChangeForgejoPasswordUseCase struct{ server domain.Server }

// NewChangeForgejoPasswordUseCase returns the use case over server.
func NewChangeForgejoPasswordUseCase(server domain.Server) ChangeForgejoPasswordUseCase {
	return ChangeForgejoPasswordUseCase{server}
}

// Execute returns why password was refused, or "". It works without the old one, which the user
// may have changed in Forgejo and forgotten.
func (u ChangeForgejoPasswordUseCase) Execute(ctx context.Context, password string) (refusal string, err error) {
	if refusal := domain.PasswordRefusal(password); refusal != "" {
		return refusal, nil
	}
	return "", u.server.ChangePassword(ctx, password)
}
