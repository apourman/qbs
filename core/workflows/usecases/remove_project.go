package usecases

import (
	"context"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

type (
	// HideProject takes a project off the list of projects.
	HideProject interface{ Execute(name string) error }
	// ClearLane removes the sandboxes of a project's workers.
	ClearLane interface {
		Execute(ctx context.Context, project lanes.Project) error
	}
)

// RemoveProjectUseCase removes a project from qbs. Its files stay as they are.
type RemoveProjectUseCase struct {
	hideProject HideProject
	clearLane   ClearLane
	find        func(name string) (lanes.Project, error)
}

// NewRemoveProjectUseCase returns the use case for the projects that find knows by name.
func NewRemoveProjectUseCase(hideProject HideProject, clearLane ClearLane, find func(name string) (lanes.Project, error)) RemoveProjectUseCase {
	return RemoveProjectUseCase{hideProject, clearLane, find}
}

// Execute takes the project off the list first, so that nobody gives it a worker while its
// sandboxes go.
func (u RemoveProjectUseCase) Execute(name string) error {
	project, err := u.find(name)
	if err != nil {
		return err
	}
	if err := u.hideProject.Execute(name); err != nil {
		return err
	}
	return u.clearLane.Execute(context.Background(), project)
}
