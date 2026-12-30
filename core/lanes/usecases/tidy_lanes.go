package usecases

import (
	"context"
	"errors"
	"path/filepath"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// TidyLanesUseCase looks after the sandboxes that an earlier qbs left.
type TidyLanesUseCase struct {
	lanes  lanes.Lanes
	shift  lanes.Shift
	calls  lanes.Calls
	rooms  lanes.Rooms
	booths lanes.Booths
}

// NewTidyLanesUseCase returns the use case over rooms.
func NewTidyLanesUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls, rooms lanes.Rooms, booths lanes.Booths) TidyLanesUseCase {
	return TidyLanesUseCase{kept, shift, calls, rooms, booths}
}

// Execute removes those of projects in folder that are gone, and stops the others that run
// with no worker or chat in them. Another qbs may look after other folders.
func (u TidyLanesUseCase) Execute(ctx context.Context, folder string) error {
	projects, err := u.lanes.Projects()
	if err != nil || len(projects) == 0 {
		return err
	}
	kept, err := u.rooms.Kept(ctx)
	if err != nil {
		return err
	}
	for _, project := range projects {
		if filepath.Dir(project.Code) != filepath.Clean(folder) || u.shift.On(project, "") || u.calls.Now(project).Open {
			continue
		}
		gone := u.lanes.Gone(project)
		for _, name := range project.Sandboxes(kept) {
			switch {
			case gone:
				err = errors.Join(err, u.rooms.Remove(ctx, name))
			case kept[name] && name == project.ChatSandbox():
				err = errors.Join(err, u.booths.Close(ctx, project))
			case kept[name]:
				err = errors.Join(err, u.rooms.Close(ctx, name))
			}
		}
	}
	return err
}
