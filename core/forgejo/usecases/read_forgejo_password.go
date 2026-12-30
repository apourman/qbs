package usecases

import (
	"context"

	"github.com/apourman/qbs/core/forgejo/domain"
)

// ReadForgejoPasswordOutput is how the user signs in.
type ReadForgejoPasswordOutput struct {
	User, Password string
	// Changed says that Password is no longer right, since the user changed it in Forgejo.
	Changed bool
}

// ReadForgejoPasswordUseCase shows the user the password of their account.
type ReadForgejoPasswordUseCase struct{ server domain.Server }

// NewReadForgejoPasswordUseCase returns the use case over server.
func NewReadForgejoPasswordUseCase(server domain.Server) ReadForgejoPasswordUseCase {
	return ReadForgejoPasswordUseCase{server}
}

// Execute tries the password, so that nobody is given a wrong one.
func (u ReadForgejoPasswordUseCase) Execute(ctx context.Context) (ReadForgejoPasswordOutput, error) {
	account, err := u.server.Account()
	if err != nil {
		return ReadForgejoPasswordOutput{}, err
	}
	knows, err := u.server.Knows(ctx)
	return ReadForgejoPasswordOutput{account.User, account.Password, !knows}, err
}
