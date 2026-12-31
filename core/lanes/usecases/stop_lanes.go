package usecases

import (
	"errors"
	"sync"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// StopLanesUseCase ends all that goes on in lanes, chats and workers alike.
type StopLanesUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
	calls lanes.Calls
}

// NewStopLanesUseCase returns the use case over shift and calls.
func NewStopLanesUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls) StopLanesUseCase {
	return StopLanesUseCase{kept, shift, calls}
}

// Execute returns when nothing of projects runs any more. What the workers made is saved. What was
// interrupted before does not wait to go on any more.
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
	err := stopChat(u.lanes, u.calls, project) // first, so that it starts no other worker
	u.shift.End(project, "")
	err = errors.Join(err, stopChat(u.lanes, u.calls, project)) // which a worker that just ended may have woken
	return errors.Join(err, leave(u.lanes, project))
}
