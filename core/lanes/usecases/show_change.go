package usecases

import (
	"context"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ShowChangeInput names a file that a worker changed.
type ShowChangeInput struct {
	Project  lanes.Project
	ID, Path string
}

// ShowChangeUseCase shows what a worker changed in a file.
type ShowChangeUseCase struct {
	lanes lanes.Lanes
	code  lanes.Code
}

// NewShowChangeUseCase returns the use case over code.
func NewShowChangeUseCase(kept lanes.Lanes, code lanes.Code) ShowChangeUseCase {
	return ShowChangeUseCase{kept, code}
}

// Execute returns it as Git writes it, or "" for a file that the worker did not change.
func (u ShowChangeUseCase) Execute(ctx context.Context, in ShowChangeInput) (string, error) {
	worker, err := u.lanes.Update(in.Project, in.ID, func(*lanes.Worker) bool { return false })
	if err != nil || worker.Made == "" {
		return "", err
	}
	return u.code.Difference(ctx, in.Project, worker, in.Path)
}
