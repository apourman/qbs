package usecases

import (
	"context"
	"errors"

	"github.com/apourman/qbs/core/forgejo/domain"
)

// ForgejoKey signs Git in to the Forgejo that comes with qbs. Key is a secret.
type ForgejoKey struct{ User, Key string }

// ReadForgejoKeyUseCase gives Git the key of the Forgejo that comes with qbs, each time Git
// asks for it.
type ReadForgejoKeyUseCase struct {
	server    domain.Server
	connected domain.Connected
	keys      domain.Keys
}

// NewReadForgejoKeyUseCase returns the use case over server, connected and keys.
func NewReadForgejoKeyUseCase(server domain.Server, connected domain.Connected, keys domain.Keys) ReadForgejoKeyUseCase {
	return ReadForgejoKeyUseCase{server, connected, keys}
}

// Execute gives none unless host, such as 127.0.0.1:25000, is where that Forgejo is, qbs
// works with it, and it runs: while it is off any program on this computer can answer
// there.
func (u ReadForgejoKeyUseCase) Execute(ctx context.Context, host string) (ForgejoKey, error) {
	account, err := u.server.Account()
	if errors.Is(err, domain.ErrNone) {
		return ForgejoKey{}, nil
	}
	if err != nil || !account.At(host) || u.connected.ConnectedAddress() != account.Address() || !u.server.Answers(ctx) {
		return ForgejoKey{}, err
	}
	key, err := u.keys.ConnectedKey()
	return ForgejoKey{account.User, key}, err
}
