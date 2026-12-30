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

// SaveInForgejoInput is the project to save.
type SaveInForgejoInput struct {
	making.SaveProjectInput
	// Report is told what happens now, in words for the user.
	Report func(doing string)
}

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

// Execute returns why it was not saved, or "".
func (u SaveInForgejoUseCase) Execute(ctx context.Context, in SaveInForgejoInput) (refusal string, err error) {
	shown, err := u.showForgejo.Execute(ctx)
	if err != nil {
		return "", err
	}
	if shown.Own == "" {
		if refusal, err := u.startForgejo.Execute(ctx, StartForgejoInput{Report: in.Report, KeepSignIn: true}); refusal != "" || err != nil {
			return refusal, err
		}
	}
	saved, err := u.saveProject.Execute(in.SaveProjectInput)
	return saved.Refusal, err
}
