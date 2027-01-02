// Package usecases finds and changes a project's notes.
package usecases

import (
	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// FindNotesUseCase says where a project's notes are.
type FindNotesUseCase struct{ disk notes.Disk }

// NewFindNotesUseCase returns the use case over disk.
func NewFindNotesUseCase(disk notes.Disk) FindNotesUseCase { return FindNotesUseCase{disk} }

// Execute finds the notes of the project whose code is in the folder project, as notes.Find does.
func (u FindNotesUseCase) Execute(project string) (shared.Notes, error) {
	return notes.Find(u.disk, project)
}
