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

// Execute returns those for project. The usual one is first, which asks for its sign-in when it is
// given work, then comes each other that the user signed in to, and that whose models are free where the
// user allowed those. Setup says when what is known of one cannot be read.
func (u ShowAgentsUseCase) Execute(project lanes.Project) (ready []ReadyAgent) {
	allowed, _ := u.lanes.FreeModels(project)
	for i, agent := range u.agents {
		models := agent.Models()
		account, _ := u.lanes.Account(agent.Name())
		if i == 0 || !account.SignedIn.IsZero() || allowed && u.agents.Free(models[0].Name) {
			ready = append(ready, ReadyAgent{agent.Name(), models})
		}
	}
	return ready
}
