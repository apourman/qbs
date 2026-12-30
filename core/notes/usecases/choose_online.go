package usecases

import (
	"slices"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// ChooseOnlineUseCase says whether the notes of a project may leave this computer.
type ChooseOnlineUseCase struct{ copies notes.Copies }

// NewChooseOnlineUseCase returns the use case over copies.
func NewChooseOnlineUseCase(copies notes.Copies) ChooseOnlineUseCase {
	return ChooseOnlineUseCase{copies}
}

// ChooseOnlineInput is the choice. Project is "" for the notes of no project.
type ChooseOnlineInput struct {
	Project string
	Online  bool
}

// Execute leaves what was saved elsewhere before as it is.
func (u ChooseOnlineUseCase) Execute(in ChooseOnlineInput) (notes.Refusal, error) {
	copies, err := u.copies.Copies()
	i := slices.IndexFunc(copies, func(c notes.Copy) bool { return c.Project() == in.Project })
	if i < 0 {
		return notes.NoSuchCopy, err
	}
	return "", copies[i].Choose(notes.ChoiceOf(in.Online))
}
