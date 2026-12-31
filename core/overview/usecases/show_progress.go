package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// ShowProgress is what ShowProgressUseCase does.
type ShowProgress interface {
	Execute(progress overview.Progress) (done func())
}

// ShowProgressUseCase shows someone who has no terminal that qbs is at work.
type ShowProgressUseCase struct{ boxes overview.ProgressBoxes }

// NewShowProgressUseCase returns the use case over boxes.
func NewShowProgressUseCase(boxes overview.ProgressBoxes) ShowProgressUseCase {
	return ShowProgressUseCase{boxes}
}

// Execute shows the box until done is called.
func (u ShowProgressUseCase) Execute(progress overview.Progress) (done func()) {
	return u.boxes.Open(progress)
}
