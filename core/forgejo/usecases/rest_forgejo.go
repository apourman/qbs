package usecases

import (
	"context"
	"errors"

	"github.com/apourman/qbs/core/forgejo/domain"
)

// RestForgejoUseCase stops the Forgejo that comes with qbs once qbs no longer works with it.
type RestForgejoUseCase struct {
	server    domain.Server
	connected domain.Connected
}

// NewRestForgejoUseCase returns the use case over server and connected.
func NewRestForgejoUseCase(server domain.Server, connected domain.Connected) RestForgejoUseCase {
	return RestForgejoUseCase{server, connected}
}

// Execute does nothing while it is the one that is connected. What is saved in it stays.
func (u RestForgejoUseCase) Execute(ctx context.Context) error {
	account, err := u.server.Account()
	if errors.Is(err, domain.ErrNone) {
		return nil
	}
	if err != nil || u.connected.ConnectedAddress() == account.Address() {
		return err
	}
	return u.server.Stop(ctx)
}
