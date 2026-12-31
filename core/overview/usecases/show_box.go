package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// ShowBoxUseCase puts a box on the screen of someone who opened qbs without a terminal.
type ShowBoxUseCase struct{ boxes overview.Boxes }

// NewShowBoxUseCase returns the use case over boxes.
func NewShowBoxUseCase(boxes overview.Boxes) ShowBoxUseCase { return ShowBoxUseCase{boxes} }

// Execute returns once the box is closed, with whether the answer was yes.
func (u ShowBoxUseCase) Execute(box overview.Box) (bool, error) { return u.boxes.Show(box) }
