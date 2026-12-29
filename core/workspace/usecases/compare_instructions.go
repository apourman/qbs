package usecases

import (
	shared "github.com/apourman/qbs/core/shared/domain"
	workspace "github.com/apourman/qbs/core/workspace/domain"
)

// CompareInstructionsUseCase compares the installed shared instructions with the built-in
// ones.
type CompareInstructionsUseCase struct {
	templates workspace.Templates
	files     workspace.InstructionFiles
	store     workspace.Store
}

// NewCompareInstructionsUseCase returns the use case over templates, files and store.
func NewCompareInstructionsUseCase(templates workspace.Templates, files workspace.InstructionFiles, store workspace.Store) CompareInstructionsUseCase {
	return CompareInstructionsUseCase{templates, files, store}
}

// Execute changes no file.
func (u CompareInstructionsUseCase) Execute() (shared.Part, error) {
	data, err := u.templates.Read("instructions.md")
	if err != nil {
		return shared.Part{}, err
	}
	rules, files, err := u.files.InstructionFiles()
	if err != nil {
		return shared.Part{}, err
	}
	return workspace.CompareInstructions(u.store, data, rules, files)
}
