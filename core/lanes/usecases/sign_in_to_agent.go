package usecases

import (
	"context"
	"errors"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// SignInToAgentUseCase lets the user sign in to the agent, with the agent's own command.
type SignInToAgentUseCase struct {
	lanes lanes.Lanes
	rooms lanes.Rooms
	agent lanes.SignInAgent
}

// NewSignInToAgentUseCase returns the use case for agent.
func NewSignInToAgentUseCase(kept lanes.Lanes, rooms lanes.Rooms, agent lanes.SignInAgent) SignInToAgentUseCase {
	return SignInToAgentUseCase{kept, rooms, agent}
}

// SignInToAgentInput is how the user meets the command: by one of the two.
type SignInToAgentInput struct {
	// Terminal is the one that they type on.
	Terminal lanes.Terminal
	// ShowLink gets the address of the page on which they sign in, in a browser on this computer.
	ShowLink func(link string)
	// Console says that they sign in with an account of the maker's Console, on the Terminal.
	Console bool
}

// answers is how long the command may take to say whether the user is signed in.
const answers = 30 * time.Second

// Execute runs the command in a sandbox of its own, and says whether the user is
// signed in after it. qbs sees nothing of what is typed or answered.
func (u SignInToAgentUseCase) Execute(ctx context.Context, in SignInToAgentInput) (signedIn bool, err error) {
	console, takes := u.agent.(lanes.ConsoleAgent)
	if in.Console && !takes {
		return false, lanes.Trouble{Text: u.agent.Name() + " has no sign-in with a Console account."}
	}
	signingIn := lanes.SandboxTo("sign-in", u.agent.Name())
	// One that broke off may have left it.
	if err := u.rooms.Remove(ctx, signingIn); err != nil {
		return false, err
	}
	if in.ShowLink != nil {
		err = u.rooms.OpenToSignIn(ctx, u.agent.Name(), signingIn)
	} else { // which needs no browser that reaches it
		_, err = u.rooms.Open(ctx, lanes.Project{}, u.agent.Name(), signingIn)
	}
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, u.rooms.Remove(context.WithoutCancel(ctx), signingIn)) }()
	switch {
	case in.Console:
		err = console.SignInToConsole(ctx, signingIn, in.Terminal)
	case in.ShowLink != nil:
		err = u.agent.SignInByLink(ctx, signingIn, in.ShowLink)
	default:
		err = u.agent.SignIn(ctx, signingIn, in.Terminal)
	}
	// It is asked also when the user gave up: Codex ends the earlier sign-in before it begins a new one.
	asking, late := context.WithTimeout(context.WithoutCancel(ctx), answers)
	defer late()
	now, problem := u.agent.SignedIn(asking, signingIn)
	at := time.Time{}
	switch {
	case problem != nil || now && err != nil: // the earlier one, if any, is as it was
		return false, errors.Join(err, problem)
	case now:
		at = time.Now()
	}
	return now, errors.Join(err, u.lanes.UpdateAccount(u.agent.Name(), func(a *lanes.Account) { a.SignedIn = at }))
}
