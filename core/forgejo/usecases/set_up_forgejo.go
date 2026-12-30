// Package usecases starts and stops the Forgejo that comes with qbs, and looks after its
// account.
package usecases

import (
	"context"
	"errors"
	"fmt"

	"github.com/apourman/qbs/core/forgejo/domain"
)

// SetUpForgejoOutput is how qbs signs in to it. Key is a secret.
type SetUpForgejoOutput struct {
	// Refusal says why there is none, or is "".
	Refusal      string
	Address, Key string
}

// SetUpForgejoInput is what the start is for.
type SetUpForgejoInput struct {
	// KeepSignIn leaves qbs signed in as it is when it works with this Forgejo already, so
	// that only a start is asked for.
	KeepSignIn bool
}

// SetUpForgejoUseCase starts the Forgejo that comes with qbs, and makes it the first time.
type SetUpForgejoUseCase struct {
	server    domain.Server
	connected domain.Connected
}

// NewSetUpForgejoUseCase returns the use case over server and connected.
func NewSetUpForgejoUseCase(server domain.Server, connected domain.Connected) SetUpForgejoUseCase {
	return SetUpForgejoUseCase{server, connected}
}

// Execute goes on with what is there, such as after the user went back to it. It makes a new
// key, since the last one is gone with the connection, and none when in says to keep the
// one there is.
func (u SetUpForgejoUseCase) Execute(ctx context.Context, in SetUpForgejoInput) (SetUpForgejoOutput, error) {
	account, err := u.server.Account()
	made := err == nil
	if err != nil && !errors.Is(err, domain.ErrNone) {
		return SetUpForgejoOutput{}, err
	}
	if other := u.connected.ConnectedAddress(); other != "" && (!made || other != account.Address()) {
		return SetUpForgejoOutput{Refusal: domain.OwnRefusal(other)}, nil
	}
	if !made {
		if account, err = u.server.Make(ctx); err != nil {
			return SetUpForgejoOutput{}, fmt.Errorf("Forgejo could not be set up: %w", err)
		}
	}
	if err := u.server.Start(ctx); err != nil {
		return SetUpForgejoOutput{}, err
	}
	if in.KeepSignIn && u.connected.ConnectedAddress() == account.Address() {
		return SetUpForgejoOutput{Address: account.Address()}, nil
	}
	key, err := u.server.Key(ctx)
	return SetUpForgejoOutput{Address: account.Address(), Key: key}, err
}
