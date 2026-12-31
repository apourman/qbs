package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// ReadyAgent is one that can be a worker now.
type ReadyAgent struct {
	// Name is what people call it.
	Name string
	// Models are those it can use, the cheapest first.
	Models []lanes.Model
}

// ShowAgentsUseCase says who can be a worker.
type ShowAgentsUseCase struct {
	lanes  lanes.Lanes
	agents lanes.Agents
}

// NewShowAgentsUseCase returns the use case for agents.
func NewShowAgentsUseCase(kept lanes.Lanes, agents lanes.Agents) ShowAgentsUseCase {
	return ShowAgentsUseCase{kept, agents}
}

// Execute returns the usual one first, which asks for its sign-in when it is given work, and each
// other that the user signed in to. Setup says when what is known of one cannot be read.
func (u ShowAgentsUseCase) Execute() (ready []ReadyAgent) {
	for i, agent := range u.agents {
		if account, _ := u.lanes.Account(agent.Name()); i == 0 || !account.SignedIn.IsZero() {
			ready = append(ready, ReadyAgent{agent.Name(), agent.Models()})
		}
	}
	return ready
}
