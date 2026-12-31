package usecases

import (
	"context"
	"errors"

	"github.com/apourman/qbs/core/forgejo/domain"
)

// ShownForgejo is how the Forgejo that comes with qbs is.
type ShownForgejo struct {
	// Address is where it answers, or "" until it was set up.
	Address, User string
	// Connected says that qbs works with it, and Running that it answers now.
	Connected, Running bool
	// Own is where the user's own Forgejo is that qbs works with instead, or "".
	Own string
	Use domain.Use
	// Release is its version and how the last update went.
	Release domain.Release
}

// ShowForgejoUseCase says how the Forgejo that comes with qbs is.
type ShowForgejoUseCase struct {
	server    domain.Server
	connected domain.Connected
}

// NewShowForgejoUseCase returns the use case over server and connected.
func NewShowForgejoUseCase(server domain.Server, connected domain.Connected) ShowForgejoUseCase {
	return ShowForgejoUseCase{server, connected}
}

// Execute changes nothing.
func (u ShowForgejoUseCase) Execute(ctx context.Context) (ShownForgejo, error) {
	shown := ShownForgejo{Own: u.connected.ConnectedAddress()}
	account, err := u.server.Account()
	if errors.Is(err, domain.ErrNone) {
		return shown, nil
	}
	if err != nil {
		return shown, err
	}
	shown.Address, shown.User = account.Address(), account.User
	if shown.Connected = shown.Own == shown.Address; shown.Connected {
		shown.Own = ""
	}
	shown.Running = u.server.Answers(ctx)
	if shown.Release, err = u.server.Release(); err != nil {
		return shown, err
	}
	shown.Use, err = u.server.Use(ctx)
	return shown, err
}
