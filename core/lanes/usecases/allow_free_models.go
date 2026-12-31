package usecases

import (
	"sync"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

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

// Execute holds at once: every worker that is at work with a free model ends when they are not
// allowed any more. What it made is kept. One that another qbs may be at cannot be ended from
// here, and the error says so.
func (u AllowFreeModelsUseCase) Execute(in AllowFreeModelsInput) error {
	if err := u.lanes.SaveFreeModels(in.Project, in.Allow); err != nil || in.Allow {
		return err
	}
	workers, err := u.lanes.Workers(in.Project)
	var ending sync.WaitGroup
	for _, worker := range workers {
		if agent, known := u.agents.Named(worker.Agent); known && lanes.Free(agent) {
			if worker.Anothers(u.shift.On(in.Project, worker.ID), func() bool { return elsewhere(u.shift, in.Project) }) {
				err = lanes.Trouble{Text: "Free models are off. Another qbs may be at a free worker here: stop it there, or stop that qbs."}
				continue
			}
			ending.Go(func() { u.shift.End(in.Project, worker.ID) }) // which waits until its work is saved
		}
	}
	ending.Wait()
	return err
}

// notAllowed says why agent may not work on project, or "". It is asked before a worker is there and
// again when one begins, since the chat can name any model and the user can change their mind.
func notAllowed(kept lanes.Lanes, project lanes.Project, agent lanes.Agent) (refusal string, err error) {
	if !lanes.Free(agent) {
		return "", nil
	}
	allowed, err := kept.FreeModels(project)
	if err != nil || allowed {
		return "", err
	}
	return "Free models are off for this project, since what they work on is sent to others. Only the user can turn them on, on the project's page.", nil
}
