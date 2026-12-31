package usecases

import (
	"context"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// GetGit has qbs use a Git of its own on a computer that has none, or a newer one of its own.
type GetGit interface {
	Execute(ctx context.Context) (refusal string)
}

// GetGitUseCase fetches it, at the user's press.
type GetGitUseCase struct{ own projects.OwnGit }

// NewGetGitUseCase returns the use case over own.
func NewGetGitUseCase(own projects.OwnGit) GetGitUseCase { return GetGitUseCase{own} }

// Execute returns why there is still none, or "".
func (u GetGitUseCase) Execute(ctx context.Context) string {
	if err := u.own.Bring(ctx); err != nil {
		return err.Error()
	}
	return ""
}
