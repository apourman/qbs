package usecases

import (
	"cmp"
	"context"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// ShownLane is a project's lane.
type ShownLane struct {
	Lane lanes.Lane
	// Workers has the latest for each item, and each that has none, the newest first.
	Workers []lanes.Worker
	// Sandboxes counts those that are kept for its workers.
	Sandboxes int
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
	workers, err := present(u.lanes, u.shift, project)
	if err != nil || len(workers) == 0 {
		return shown, err
	}
	seen := map[string]bool{}
	for i := len(workers) - 1; i >= 0; i-- {
		if item := cmp.Or(workers[i].Item, "worker "+workers[i].ID); !seen[item] {
			seen[item], shown.Workers = true, append(shown.Workers, workers[i])
		}
	}
	// A sandbox that cannot be counted is no reason to hide the rest.
	kept, _ := u.rooms.Kept(ctx)
	delete(kept, project.ChatSandbox())
	shown.Sandboxes = len(project.Sandboxes(kept))
	return shown, nil
}
