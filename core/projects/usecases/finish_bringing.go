package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// FinishBringingUseCase says that a project is here with all that belongs to it.
type FinishBringingUseCase struct{ copies projects.Copies }

// NewFinishBringingUseCase returns the use case over copies.
func NewFinishBringingUseCase(copies projects.Copies) FinishBringingUseCase {
	return FinishBringingUseCase{copies}
}

// Execute has the project called name be like any other from then on.
func (u FinishBringingUseCase) Execute(name string) error { return u.copies.Finish(name) }
