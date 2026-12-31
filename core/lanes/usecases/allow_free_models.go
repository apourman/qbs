package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// AllowFreeModelsInput is the user's word on a project.
type AllowFreeModelsInput struct {
	Project lanes.Project
	Allow   bool
}

// AllowFreeModelsUseCase lets a project's work go to free models, or keeps it from them.
type AllowFreeModelsUseCase struct {
	lanes  lanes.Lanes
	shift  lanes.Shift
	agents lanes.Agents
}

// NewAllowFreeModelsUseCase returns the use case for agents.
func NewAllowFreeModelsUseCase(kept lanes.Lanes, shift lanes.Shift, agents lanes.Agents) AllowFreeModelsUseCase {
	return AllowFreeModelsUseCase{kept, shift, agents}
}

// Execute holds at once: a worker that is at work with a free model ends when they are not allowed
// any more. What it made is kept.
func (u AllowFreeModelsUseCase) Execute(in AllowFreeModelsInput) error {
	if err := u.lanes.SaveFreeModels(in.Project, in.Allow); err != nil || in.Allow {
		return err
	}
	workers, err := u.lanes.Workers(in.Project)
	for _, worker := range workers {
		if u.agents.Free(worker.Model) {
			u.shift.End(in.Project, worker.ID)
		}
	}
	return err
}

// notAllowed says why model may not work on project, or "". It is asked before a worker is there and
// again when one begins, since the chat can name any model and the user can change their mind.
func notAllowed(kept lanes.Lanes, agents lanes.Agents, project lanes.Project, model string) (refusal string, err error) {
	if !agents.Free(model) {
		return "", nil
	}
	allowed, err := kept.FreeModels(project)
	if err != nil || allowed {
		return "", err
	}
	return "Free models are off for this project, since what they work on is sent to others. Only the user can turn them on, on the project's page.", nil
}
