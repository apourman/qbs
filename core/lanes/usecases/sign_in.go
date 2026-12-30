package usecases

import (
	"context"
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// SignInUseCase lets the user sign in to the agent, with the agent's own command.
type SignInUseCase struct {
	rooms lanes.Rooms
	agent lanes.Agent
}

// NewSignInUseCase returns the use case for agent.
func NewSignInUseCase(rooms lanes.Rooms, agent lanes.Agent) SignInUseCase {
	return SignInUseCase{rooms, agent}
}

// signingIn names the sandbox that is there only for that.
const signingIn = "qbs-sign-in"

// Execute runs the command on terminal, in a sandbox of its own, and says whether the user is
// signed in after it. qbs sees nothing of what is typed or answered.
func (u SignInUseCase) Execute(ctx context.Context, terminal lanes.Terminal) (signedIn bool, err error) {
	// One that broke off may have left it.
	if err := u.rooms.Remove(ctx, signingIn); err != nil {
		return false, err
	}
	if err := u.rooms.Open(ctx, signingIn); err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, u.rooms.Remove(context.WithoutCancel(ctx), signingIn)) }()
	if err := u.agent.SignIn(ctx, signingIn, terminal); err != nil {
		return false, err
	}
	return u.agent.SignedIn(ctx, signingIn)
}
