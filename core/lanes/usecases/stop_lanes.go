package usecases

import (
	"errors"
	"sync"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// StopLanesUseCase ends all that goes on in lanes, chats and workers alike.
type StopLanesUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	calls   lanes.Calls
	servers lanes.Servers
}

// NewStopLanesUseCase returns the use case over shift and calls.
func NewStopLanesUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls, servers lanes.Servers) StopLanesUseCase {
	return StopLanesUseCase{kept, shift, calls, servers}
}

// Execute returns when nothing of projects runs any more. What the workers made is saved. What was
// interrupted before still waits to go on.
func (u StopLanesUseCase) Execute(projects []lanes.Project) error {
	problems := make([]error, len(projects))
	var all sync.WaitGroup
	for i, project := range projects {
		all.Go(func() { problems[i] = u.one(project) })
	}
	all.Wait()
	return errors.Join(problems...)
}

func (u StopLanesUseCase) one(project lanes.Project) error {
	err := errors.Join(stopChat(u.lanes, u.calls, project), stopList(u.lanes, project)) // first, so that it starts no other worker
	u.shift.End(project, "")
	u.servers.End(project)
	return errors.Join(err, stopChat(u.lanes, u.calls, project)) // which a worker that just ended may have woken
}

// stopList has nothing more of the list of project started.
func stopList(kept lanes.Lanes, project lanes.Project) error {
	chat, err := kept.Chat(project)
	if err != nil || len(chat.List.Items) == 0 || chat.List.Stopped {
		return err
	}
	_, err = kept.UpdateChat(project, func(c *lanes.Chat) { c.List.Stopped = true })
	return err
}
