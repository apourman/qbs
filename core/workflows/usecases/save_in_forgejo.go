package usecases

import (
	"context"

	forgejo "github.com/apourman/qbs/core/forgejo/usecases"
	making "github.com/apourman/qbs/core/projects/usecases"
)

// The use cases SaveInForgejoUseCase runs.
type (
	// ShowForgejo says how the Forgejo that comes with qbs stands.
	ShowForgejo interface {
		Execute(ctx context.Context) (forgejo.ShownForgejo, error)
	}
	// SaveProject saves a project that there is.
	SaveProject interface {
		Execute(in making.SaveProjectInput) (making.SavedProject, error)
	}
)

// SaveInForgejoUseCase saves a project that there is, starting the Forgejo that comes with
// qbs first unless the user has one of their own.
type SaveInForgejoUseCase struct {
	showForgejo  ShowForgejo
	startForgejo StartForgejo
	saveProject  SaveProject
}

// NewSaveInForgejoUseCase returns the use case over the use cases it runs.
func NewSaveInForgejoUseCase(showForgejo ShowForgejo, startForgejo StartForgejo, saveProject SaveProject) SaveInForgejoUseCase {
	return SaveInForgejoUseCase{showForgejo, startForgejo, saveProject}
}

// Execute has in.Report, which it needs, hear of the start too.
func (u SaveInForgejoUseCase) Execute(ctx context.Context, in making.SaveProjectInput) (making.SavedProject, error) {
	shown, err := u.showForgejo.Execute(ctx)
	if err != nil {
		return making.SavedProject{}, err
	}
	if shown.Own == "" {
		if refusal, err := u.startForgejo.Execute(ctx, StartForgejoInput{Report: in.Report, KeepSignIn: true}); refusal != "" || err != nil {
			return making.SavedProject{Refusal: refusal}, err
		}
	}
	return u.saveProject.Execute(in)
}
