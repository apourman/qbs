package usecases

import (
	"context"

	forgejo "github.com/apourman/qbs/core/forgejo/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	"github.com/apourman/qbs/core/sandboxes/domain"
	sandboxes "github.com/apourman/qbs/core/sandboxes/usecases"
)

// The use cases about the Forgejo that qbs works with.
type (
	// ShowSandboxes says whether sandboxes are ready.
	ShowSandboxes interface {
		Execute(ctx context.Context) (sandboxes.ShownSandboxes, error)
	}
	// SetUpSandboxes makes them ready.
	SetUpSandboxes interface {
		Execute(ctx context.Context, input sandboxes.SetUpSandboxesInput) (refusal string, err error)
	}
	// SetUpForgejo starts the Forgejo that comes with qbs, and makes it the first time.
	SetUpForgejo interface {
		Execute(ctx context.Context, in forgejo.SetUpForgejoInput) (forgejo.SetUpForgejoOutput, error)
	}
	// ConnectForgejo has qbs work with a Forgejo.
	ConnectForgejo interface {
		Execute(login projects.Login) (refusal string, err error)
	}
	// DisconnectForgejo has it work with none.
	DisconnectForgejo interface{ Execute() error }
	// RestForgejo stops the one that comes with qbs unless qbs works with it.
	RestForgejo interface {
		Execute(ctx context.Context) error
	}
)

// StartForgejoInput is how the start is followed.
type StartForgejoInput struct {
	// Report is told what happens now, in words for the user.
	Report func(doing string)
	// KeepSignIn leaves qbs signed in as it is when it works with this Forgejo already.
	KeepSignIn bool
}

// StartForgejoUseCase has qbs work with the Forgejo that comes with it, from nothing.
type StartForgejoUseCase struct {
	showSandboxes  ShowSandboxes
	setUpSandboxes SetUpSandboxes
	setUpForgejo   SetUpForgejo
	connectForgejo ConnectForgejo
}

// NewStartForgejoUseCase returns the use case over the use cases it runs.
func NewStartForgejoUseCase(showSandboxes ShowSandboxes, setUpSandboxes SetUpSandboxes, setUpForgejo SetUpForgejo, connectForgejo ConnectForgejo) StartForgejoUseCase {
	return StartForgejoUseCase{showSandboxes, setUpSandboxes, setUpForgejo, connectForgejo}
}

// Execute makes sandboxes ready first where they are not. It can be run again after a failure,
// and returns why it cannot be, or "".
func (u StartForgejoUseCase) Execute(ctx context.Context, in StartForgejoInput) (refusal string, err error) {
	shown, err := u.showSandboxes.Execute(ctx)
	if err != nil {
		return "", err
	}
	if shown.Ready == domain.No {
		if refusal, err := u.setUpSandboxes.Execute(ctx, sandboxes.SetUpSandboxesInput{Report: in.Report}); refusal != "" || err != nil {
			return refusal, err
		}
	}
	in.Report("Starting Forgejo. The first time, this takes about a minute")
	made, err := u.setUpForgejo.Execute(ctx, forgejo.SetUpForgejoInput{KeepSignIn: in.KeepSignIn})
	if made.Refusal != "" || err != nil || made.Key == "" { // without a key qbs is signed in
		return made.Refusal, err
	}
	return u.connectForgejo.Execute(projects.Login{Address: made.Address, Token: made.Key})
}
