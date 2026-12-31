package usecases

import (
	backlog "github.com/apourman/qbs/core/backlog/domain"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// ShowItem says how an item is coming on in its lane.
type ShowItem interface {
	Execute(in workers.ShowItemInput) (workers.ShownItem, error)
}

// AskLaneUseCase says what keeps an item from being done. Backlog asks it before every change
// that marks one so.
type AskLaneUseCase struct {
	showItem ShowItem
	project  lanes.Project
}

// NewAskLaneUseCase returns the use case for the items of project.
func NewAskLaneUseCase(showItem ShowItem, project lanes.Project) AskLaneUseCase {
	return AskLaneUseCase{showItem, project}
}

// Execute returns "" when nothing does.
func (u AskLaneUseCase) Execute(id string) (backlog.Refusal, error) {
	shown, err := u.showItem.Execute(workers.ShowItemInput{Project: u.project, Item: id})
	switch {
	case err != nil:
		return "", err
	case shown.Worker.State == lanes.Working, shown.Worker.State == lanes.Asking:
		return backlog.AtWork, nil
	case shown.Worker.WaitsForCheck():
		return backlog.Unchecked, nil
	}
	return "", nil
}
