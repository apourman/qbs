package usecases

import (
	"errors"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// LeaveCutOff leaves what was interrupted in a lane.
type LeaveCutOff interface {
	Execute(project lanes.Project) ([]lanes.WorkerEnded, error)
}

// LeaveInterruptedUseCase leaves what was interrupted as the user says, with what that means for
// the items.
type LeaveInterruptedUseCase struct {
	leaveCutOff LeaveCutOff
	listItems   ListItems
	updateItem  UpdateItem
}

// NewLeaveInterruptedUseCase returns the use case for the backlog that listItems reads.
func NewLeaveInterruptedUseCase(leaveCutOff LeaveCutOff, listItems ListItems, updateItem UpdateItem) LeaveInterruptedUseCase {
	return LeaveInterruptedUseCase{leaveCutOff, listItems, updateItem}
}

// Execute has the items of the workers that had made nothing be open again, as stopping does.
func (u LeaveInterruptedUseCase) Execute(project lanes.Project) error {
	ended, err := u.leaveCutOff.Execute(project)
	for _, one := range ended {
		err = errors.Join(err, openAgain(u.listItems, u.updateItem, one.Item))
	}
	return err
}
