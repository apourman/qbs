package usecases

import (
	"context"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// OutlineProjectUseCase says what is in a project, for its chat.
type OutlineProjectUseCase struct{ code lanes.Code }

// NewOutlineProjectUseCase returns the use case over code.
func NewOutlineProjectUseCase(code lanes.Code) OutlineProjectUseCase {
	return OutlineProjectUseCase{code}
}

// Execute reads the history on this computer.
func (u OutlineProjectUseCase) Execute(ctx context.Context, project lanes.Project) (lanes.Outline, error) {
	return u.code.Outline(ctx, project)
}
