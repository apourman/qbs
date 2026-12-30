package usecases

import (
	"context"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// CopyWorkInput names a worker that has ended.
type CopyWorkInput struct {
	Project lanes.Project
	ID      string
}

// CopyWorkUseCase gives the user what a worker made, to check before they bring it in.
type CopyWorkUseCase struct {
	lanes lanes.Lanes
	code  lanes.Code
}

// NewCopyWorkUseCase returns the use case over code.
func NewCopyWorkUseCase(kept lanes.Lanes, code lanes.Code) CopyWorkUseCase {
	return CopyWorkUseCase{kept, code}
}

// Execute writes the files to a folder of their own. No setting, hook or history comes along,
// and nothing in it was run.
func (u CopyWorkUseCase) Execute(ctx context.Context, in CopyWorkInput) (refusal string, err error) {
	worker, err := u.lanes.Update(in.Project, in.ID, func(*lanes.Worker) bool { return false })
	if err != nil {
		return "", err
	}
	if worker.State == lanes.Working || worker.Made == "" {
		return "There is nothing of this worker to copy.", nil
	}
	folder, err := u.code.Copy(ctx, in.Project, worker)
	if err != nil {
		return "", err
	}
	_, err = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { w.Copy = folder; return true })
	return "", err
}
