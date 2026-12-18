package usecases

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	workspace "github.com/apourman/qbs/qbs/workspace/domain"
)

const (
	instructionBlockStart = "<!-- qbs:begin -->"
	instructionBlockEnd   = "<!-- qbs:end -->"
)

// legacyInstructions lists the exact per-repository instruction files that
// older QBS versions wrote before instructions moved to global harness files.
var legacyInstructions = map[string][]string{
	"AGENTS.md": {"legacy/qbs-agents-v1.md", "legacy/qbs-agents-v2.md"},
	"CLAUDE.md": {"legacy/qbs-claude-v1.md", "legacy/qbs-claude-v2.md"},
}

// SyncInstructions installs the shared QBS instructions where each harness
// reads user-level instructions, and returns the files it installed. The
// rules file is QBS's own; in each shared file, which the user also edits,
// QBS maintains only a marked block and leaves the rest untouched.
func (s Service) SyncInstructions() ([]string, error) {
	data, err := s.Template("instructions.md")
	if err != nil {
		return nil, err
	}
	rules, shared, err := s.InstructionFiles()
	if err != nil {
		return nil, err
	}
	if err := s.writeChanged(rules, data); err != nil {
		return nil, fmt.Errorf("install %s: %w", rules, err)
	}
	paths := []string{rules}
	for _, path := range shared {
		if err := s.upsertInstructionBlock(path, data); err != nil {
			return nil, fmt.Errorf("install %s: %w", path, err)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func (s Service) upsertInstructionBlock(path string, data []byte) error {
	existing, err := s.Store.Read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content := string(existing)
	block := instructionBlockStart + "\n" + string(data) + instructionBlockEnd + "\n"
	start := strings.Index(content, instructionBlockStart)
	end := strings.Index(content, instructionBlockEnd)
	switch {
	case start >= 0 && end > start:
		end += len(instructionBlockEnd)
		if end < len(content) && content[end] == '\n' {
			end++
		}
		content = content[:start] + block + content[end:]
	case start >= 0 || end >= 0:
		return fmt.Errorf("found an incomplete QBS block; restore both %s and %s or remove both", instructionBlockStart, instructionBlockEnd)
	case content == "":
		content = block
	default:
		content = strings.TrimRight(content, "\n") + "\n\n" + block
	}
	if content == string(existing) {
		return nil
	}
	return s.Store.Write(path, []byte(content))
}

// writeChanged writes data to path unless path already holds it.
func (s Service) writeChanged(path string, data []byte) error {
	if existing, err := s.Store.Read(path); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	return s.Store.Write(path, data)
}

// removeLegacyInstructions deletes per-repository instruction files that are
// exact copies of what an older QBS version wrote, and drops their Git exclude
// entries once no file remains to hide. Edited copies are preserved with a
// warning so no user change is lost.
func (s Service) removeLegacyInstructions(repo workspace.Repository, record warn) error {
	tracked, err := s.Tracked(repo.Root, "AGENTS.md", "CLAUDE.md")
	if err != nil {
		return fmt.Errorf("inspect tracked instruction files: %w", err)
	}
	var gone []string
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if slices.Contains(tracked, name) {
			continue
		}
		path := filepath.Join(repo.Root, name)
		info, err := s.Store.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			gone = append(gone, name)
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := s.Store.Read(path)
		if err != nil {
			return err
		}
		switch {
		case s.isLegacyInstruction(name, data):
			if err := s.Store.Remove(path); err != nil {
				return err
			}
			gone = append(gone, name)
		case bytes.HasPrefix(data, []byte("<!-- qbs-managed-instruction:")):
			record("preserving edited QBS file %s; shared instructions now come from qbs sync, so remove it once your changes are elsewhere", path)
		}
	}
	return s.removeExcludeEntries(filepath.Join(repo.CommonDir, "info", "exclude"), gone)
}

func (s Service) isLegacyInstruction(name string, data []byte) bool {
	for _, template := range legacyInstructions[name] {
		legacy, err := s.Template(template)
		if err == nil && bytes.Equal(data, legacy) {
			return true
		}
	}
	return false
}

func (s Service) removeExcludeEntries(path string, entries []string) error {
	data, err := s.Store.Read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	drop := make(map[string]bool)
	for _, entry := range entries {
		drop[entry] = true
	}
	lines := strings.SplitAfter(string(data), "\n")
	kept := lines[:0]
	for _, line := range lines {
		if !drop[strings.TrimSpace(line)] {
			kept = append(kept, line)
		}
	}
	if len(kept) == len(lines) {
		return nil
	}
	return s.Store.Write(path, []byte(strings.Join(kept, "")))
}
