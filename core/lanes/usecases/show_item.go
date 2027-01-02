package usecases

import (
	"path/filepath"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ShowItemInput names a backlog item.
type ShowItemInput struct {
	Project lanes.Project
	Item    string
}

// ShownItem is what workers did for an item.
type ShownItem struct {
	// Worker is the latest that was given it, or has no ID when there was none.
	Worker lanes.Worker
	// Closing says that its work is over and its sandbox is not closed yet. The item is as it was
	// before only after that.
	Closing bool
	Lane    lanes.Lane
}

// ShowItemUseCase says how an item is coming on.
type ShowItemUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
}

// NewShowItemUseCase returns the use case over kept.
func NewShowItemUseCase(kept lanes.Lanes, shift lanes.Shift) ShowItemUseCase {
	return ShowItemUseCase{kept, shift}
}

// Execute looks among the workers of the project.
func (u ShowItemUseCase) Execute(in ShowItemInput) (ShownItem, error) {
	lane, err := u.lanes.Lane(in.Project)
	if err != nil {
		return ShownItem{}, err
	}
	workers, err := present(u.lanes, u.shift, in.Project)
	shown := ShownItem{Lane: lane}
	for _, worker := range workers {
		if worker.Item == in.Item {
			shown.Worker = worker
		}
	}
	shown.Closing = shown.Worker.ID != "" && shown.Worker.State != lanes.Working && u.shift.On(in.Project, shown.Worker.ID)
	return shown, err
}

// present returns the workers of project, without calling one at work whose qbs is gone. It only
// says so: TidyLanesUseCase saves what such a one made and ends it. While another qbs serves the
// folder, it may be at any of them, so they stay at work.
func present(kept lanes.Lanes, shift lanes.Shift, project lanes.Project) ([]lanes.Worker, error) {
	workers, err := kept.Workers(project)
	for i := range workers {
		if workers[i], err = asItIs(kept, shift, project, workers[i]); err != nil {
			return nil, err
		}
	}
	return workers, err
}

// asItIs returns worker as present does.
func asItIs(kept lanes.Lanes, shift lanes.Shift, project lanes.Project, worker lanes.Worker) (lanes.Worker, error) {
	if worker.State != lanes.Working || shift.On(project, worker.ID) || elsewhere(shift, project) {
		return worker, nil
	}
	// It may have ended by itself since.
	worker, err := kept.Worker(project, worker.ID)
	if err == nil && worker.State == lanes.Working && !shift.On(project, worker.ID) {
		worker.Lost()
	}
	return worker, err
}

// elsewhere reports whether another qbs serves the folder that project is in.
func elsewhere(shift lanes.Shift, project lanes.Project) bool {
	return shift.Elsewhere(filepath.Dir(project.Code))
}
