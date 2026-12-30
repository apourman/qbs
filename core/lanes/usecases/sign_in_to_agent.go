package usecases

import (
	"context"
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// SignInToAgentUseCase lets the user sign in to the agent, with the agent's own command.
type SignInToAgentUseCase struct {
	rooms lanes.Rooms
	agent lanes.Agent
}

// NewSignInToAgentUseCase returns the use case for agent.
func NewSignInToAgentUseCase(rooms lanes.Rooms, agent lanes.Agent) SignInToAgentUseCase {
	return SignInToAgentUseCase{rooms, agent}
}

// signingIn names the sandbox that is there only for that.
const signingIn = "qbs-sign-in"

// Execute runs the command on terminal, in a sandbox of its own, and says whether the user is
// signed in after it. qbs sees nothing of what is typed or answered.
func (u SignInToAgentUseCase) Execute(ctx context.Context, terminal lanes.Terminal) (signedIn bool, err error) {
	// One that broke off may have left it.
	if err := u.rooms.Remove(ctx, signingIn); err != nil {
		return false, err
	}
	if _, err := u.rooms.Open(ctx, lanes.Project{}, signingIn); err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, u.rooms.Remove(context.WithoutCancel(ctx), signingIn)) }()
	if err := u.agent.SignIn(ctx, signingIn, terminal); err != nil {
		return false, err
	}
	return u.agent.SignedIn(ctx, signingIn)
}
