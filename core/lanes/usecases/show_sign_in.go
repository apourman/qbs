package usecases

import (
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ShownSignIn is what qbs knows of the sign-in to an agent.
type ShownSignIn struct {
	// Agent is what people call it.
	Agent string
	// At is when the user last signed in, or the zero time.
	At time.Time
}

// ShowSignInUseCase says it without asking the agent, which would take a sandbox.
type ShowSignInUseCase struct {
	lanes lanes.Lanes
	agent lanes.Agent
}

// NewShowSignInUseCase returns the use case for agent.
func NewShowSignInUseCase(kept lanes.Lanes, agent lanes.Agent) ShowSignInUseCase {
	return ShowSignInUseCase{kept, agent}
}

// Execute returns it.
func (u ShowSignInUseCase) Execute() (ShownSignIn, error) {
	account, err := u.lanes.Account(u.agent.Name())
	return ShownSignIn{u.agent.Name(), account.SignedIn}, err
}
