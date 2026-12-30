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
	copy, err := copyOf(u.copies, in.Project)
	if copy == nil {
		return notes.NoSuchCopy, err
	}
	return "", copy.Choose(notes.ChoiceOf(in.Online))
}

// copyOf returns that of project, or nil when there is none, or none could be read.
func copyOf(copies notes.Copies, project string) (notes.Copy, error) {
	all, err := copies.Copies()
	if i := slices.IndexFunc(all, func(c notes.Copy) bool { return c.Project() == project }); i >= 0 {
		return all[i], nil // what is wrong with others does not matter
	}
	return nil, err
}
