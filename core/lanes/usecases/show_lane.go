package usecases

import (
	"context"
	"maps"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ShownLane is a project's lane.
type ShownLane struct {
	Lane lanes.Lane
	// Workers has the latest for each item, and each that has none, the newest first.
	Workers []lanes.Worker
	// Sandboxes counts those that are kept for its workers.
	Sandboxes int
	// FreeModels says that the user allowed them here.
	FreeModels bool
	// Unsaved says that one of them holds work that could not be saved, which clearing loses.
	Unsaved bool
}

// ShowLaneUseCase says what a project's workers do, and what they cannot.
type ShowLaneUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
	rooms lanes.Rooms
}

// NewShowLaneUseCase returns the use case over kept.
func NewShowLaneUseCase(kept lanes.Lanes, shift lanes.Shift, rooms lanes.Rooms) ShowLaneUseCase {
	return ShowLaneUseCase{kept, shift, rooms}
}

// Execute reads the lane.
func (u ShowLaneUseCase) Execute(ctx context.Context, project lanes.Project) (ShownLane, error) {
	lane, err := u.lanes.Lane(project)
	if err != nil {
		return ShownLane{}, err
	}
	shown := ShownLane{Lane: lane}
	if shown.FreeModels, err = u.lanes.FreeModels(project); err != nil {
		return shown, err
	}
	workers, err := present(u.lanes, u.shift, project)
	if err != nil || len(workers) == 0 {
		return shown, err
	}
	shown.Workers = lanes.Latest(workers)
	for _, w := range workers {
		// One at work holds its own sandbox too, and saves it. One that waits has not come to that.
		shown.Unsaved = shown.Unsaved || w.Sandbox != "" && (w.Waiting || !u.shift.On(project, w.ID))
	}
	// A sandbox that cannot be counted is no reason to hide the rest.
	kept, _ := u.rooms.Kept(ctx)
	delete(kept, project.ChatSandbox())
	maps.DeleteFunc(kept, func(name string, _ bool) bool { return project.Serves(name) })
	shown.Sandboxes = len(project.Sandboxes(kept))
	return shown, nil
}
