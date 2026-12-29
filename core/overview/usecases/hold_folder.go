package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// HoldFolderUseCase makes the starts for one folder take turns.
type HoldFolderUseCase struct{ records overview.Records }

// NewHoldFolderUseCase returns the use case over records.
func NewHoldFolderUseCase(records overview.Records) HoldFolderUseCase {
	return HoldFolderUseCase{records}
}

// Execute waits for its turn, which lasts until release is called.
func (u HoldFolderUseCase) Execute(folder string) (release func()) { return u.records.Hold(folder) }
