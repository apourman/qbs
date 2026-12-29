package usecases

import (
	"errors"
	"fmt"
	"io/fs"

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
	own, err := u.store.Read(rules)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return shared.Part{}, fmt.Errorf("inspect %s: %w", rules, err)
	}
	installed, differs := err == nil, string(own) != string(data)
	for _, path := range files {
		existing, err := u.store.Read(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return shared.Part{}, fmt.Errorf("inspect %s: %w", path, err)
		}
		installed = installed || workspace.HasInstructionBlock(string(existing))
		// Half a block is not what qbs ships either, and qbs sync says what to do about it.
		content, err := workspace.WithInstructionBlock(string(existing), data)
		differs = differs || err != nil || content != string(existing)
	}
	return shared.Part{Installed: installed, Behind: installed && differs}, nil
}
