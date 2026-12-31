package usecases

import (
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// LeaveCutOff leaves what was interrupted in a lane.
type LeaveCutOff interface {
	Execute(project lanes.Project) ([]lanes.WorkerEnded, error)
}

// LeaveInterruptedWorkUseCase leaves what was interrupted as the user says, with what that means for
// the items.
type LeaveInterruptedWorkUseCase struct {
	leaveCutOff LeaveCutOff
	listItems   ListItems
	updateItem  UpdateItem
}

// NewLeaveInterruptedWorkUseCase returns the use case for the backlog that listItems reads.
func NewLeaveInterruptedWorkUseCase(leaveCutOff LeaveCutOff, listItems ListItems, updateItem UpdateItem) LeaveInterruptedWorkUseCase {
	return LeaveInterruptedWorkUseCase{leaveCutOff, listItems, updateItem}
}

// Execute has the items of the workers that had made nothing be open again, as stopping does.
func (u LeaveInterruptedWorkUseCase) Execute(project lanes.Project) error {
	ended, err := u.leaveCutOff.Execute(project)
	for _, one := range ended {
		err = errors.Join(err, openAgain(u.listItems, u.updateItem, one.Item))
	}
	return err
}
