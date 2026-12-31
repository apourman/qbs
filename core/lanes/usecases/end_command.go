package usecases

import (
	"context"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// EndCommandInput names a worker that is at work.
type EndCommandInput struct {
	Project lanes.Project
	ID      string
}

// EndCommandUseCase ends the command that a worker waits for. The worker goes on without it.
type EndCommandUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
	rooms lanes.Rooms
}

// NewEndCommandUseCase returns the use case over rooms.
func NewEndCommandUseCase(kept lanes.Lanes, shift lanes.Shift, rooms lanes.Rooms) EndCommandUseCase {
	return EndCommandUseCase{kept, shift, rooms}
}

// Execute refuses when the worker runs none.
func (u EndCommandUseCase) Execute(ctx context.Context, in EndCommandInput) (refusal string, err error) {
	worker, err := u.lanes.Worker(in.Project, in.ID)
	if err != nil {
		return "", err
	}
	sandbox := u.shift.Sandbox(in.Project, in.ID)
	if sandbox == "" {
		return "This worker is not at work.", nil
	}
	ended, err := u.rooms.EndCommands(ctx, sandbox)
	if err != nil {
		return "", err
	}
	if ended == 0 {
		return "It runs no command at the moment.", nil
	}
	_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { c.Note("Ended a command that hung: " + worker.Title) })
	return "", err
}
