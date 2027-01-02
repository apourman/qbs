package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// RemindOfListUseCase has a project's chat go on with its list after the user did something that may
// have held it up, such as checking an item that others wait for.
type RemindOfListUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	calls   lanes.Calls
	backlog lanes.Backlog
}

// NewRemindOfListUseCase returns the use case over kept, for the project that backlog is of.
func NewRemindOfListUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls, backlog lanes.Backlog) RemindOfListUseCase {
	return RemindOfListUseCase{kept, shift, calls, backlog}
}

// Execute says nothing to a chat that has nothing to go on with, since each answer uses the user's plan.
func (u RemindOfListUseCase) Execute(project lanes.Project) error {
	list, places, err := placesOf(u.lanes, u.shift, u.backlog, project)
	if err != nil || !list.Going(places) {
		return err
	}
	if lane, err := u.lanes.Lane(project); err != nil || lane.Missing != "" {
		return err
	}
	if _, err = u.lanes.UpdateChat(project, func(c *lanes.Chat) {
		c.Tell("Something of the list can go on now. See with list what, and do it.")
	}); err != nil {
		return err
	}
	return wake(u.lanes, u.calls, project)
}

// wake has the chat of project hear what it was not told yet, unless it was interrupted: it then hears
// of it when the user has it carry on.
func wake(kept lanes.Lanes, calls lanes.Calls, project lanes.Project) error {
	chat, err := kept.Chat(project)
	if err == nil && chat.Trouble.Help != lanes.CarryOn {
		calls.Wake(project)
	}
	return err
}
