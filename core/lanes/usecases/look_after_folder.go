package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// LookAfterFolderUseCase has this qbs look after the workers of a folder's projects, when no
// other qbs does.
type LookAfterFolderUseCase struct{ shift lanes.Shift }

// NewLookAfterFolderUseCase returns the use case over shift.
func NewLookAfterFolderUseCase(shift lanes.Shift) LookAfterFolderUseCase {
	return LookAfterFolderUseCase{shift}
}

// Execute returns false while another qbs does, and its workers are then changed only there.
func (u LookAfterFolderUseCase) Execute(folder string) bool { return u.shift.Claim(folder) }
