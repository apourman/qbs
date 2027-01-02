package usecases

import (
	"context"
	"errors"

	"github.com/apourman/qbs/core/forgejo/domain"
)

// KeepForgejoUseCase has the Forgejo that comes with qbs running while qbs works with it.
type KeepForgejoUseCase struct {
	server    domain.Server
	connected domain.Connected
}

// NewKeepForgejoUseCase returns the use case over server and connected.
func NewKeepForgejoUseCase(server domain.Server, connected domain.Connected) KeepForgejoUseCase {
	return KeepForgejoUseCase{server, connected}
}

// Execute does nothing for someone with a Forgejo of their own, or none.
func (u KeepForgejoUseCase) Execute(ctx context.Context) error {
	account, err := u.server.Account()
	if errors.Is(err, domain.ErrNone) {
		return nil
	}
	if err != nil || u.connected.ConnectedAddress() != account.Address() {
		return err
	}
	return u.server.Start(ctx)
}
