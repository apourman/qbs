package usecases

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	workspace "github.com/apourman/qbs/core/workspace/domain"
)

// SyncInstructionsUseCase installs the shared QBS instructions where each
// harness reads user-level instructions.
type SyncInstructionsUseCase struct {
	templates workspace.Templates
	files     workspace.InstructionFiles
	store     workspace.Store
}

// NewSyncInstructionsUseCase returns the use case over templates, files and
// store.
func NewSyncInstructionsUseCase(templates workspace.Templates, files workspace.InstructionFiles, store workspace.Store) SyncInstructionsUseCase {
	return SyncInstructionsUseCase{templates, files, store}
}

// Execute installs the instructions and returns the files it installed. The
// rules file is QBS's own; in each shared file, which the user also edits,
// QBS maintains only a marked block and leaves the rest untouched.
func (u SyncInstructionsUseCase) Execute() ([]string, error) {
	data, err := u.templates.Read("instructions.md")
	if err != nil {
		return nil, err
	}
	rules, shared, err := u.files.InstructionFiles()
	if err != nil {
		return nil, err
	}
	if err := u.writeChanged(rules, data); err != nil {
		return nil, fmt.Errorf("install %s: %w", rules, err)
	}
	paths := []string{rules}
	for _, path := range shared {
		if err := u.upsertInstructionBlock(path, data); err != nil {
			return nil, fmt.Errorf("install %s: %w", path, err)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func (u SyncInstructionsUseCase) upsertInstructionBlock(path string, data []byte) error {
	existing, err := u.store.Read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content, err := workspace.WithInstructionBlock(string(existing), data)
	if err != nil || content == string(existing) {
		return err
	}
	return u.store.Write(path, []byte(content))
}

// writeChanged writes data to path unless path already holds it.
func (u SyncInstructionsUseCase) writeChanged(path string, data []byte) error {
	if existing, err := u.store.Read(path); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	return u.store.Write(path, data)
}
