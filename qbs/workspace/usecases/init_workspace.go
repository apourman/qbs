// Package usecases holds the use cases for a repository's local AI workspace
// and the user's harnesses: provisioning the workspace, finding the backlog a
// repository's worktrees share, and installing the shared QBS instructions
// where each harness reads them.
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

var projectSkillDirectories = []string{
	".agents/skills",
	".claude/skills",
	".opencode/skills",
}

// contextDirectories hold shared, Git-ignored project knowledge. Each may be a
// link to a directory elsewhere, such as a notes vault.
var contextDirectories = []string{".artifacts", ".backlog/items", ".research", ".specs"}

var provisionedPathspecs = []string{
	".agents/skills",
	".claude/agents",
	".claude/skills",
	".codex/agents",
	".opencode/agents",
	".opencode/skills",
	".artifacts",
	".backlog",
	".research",
	".specs",
	"docs/agents",
}

// warn records a warning about a local file the use case preserved.
type warn func(format string, args ...any)

// InitWorkspaceUseCase provisions a repository's local AI workspace.
type InitWorkspaceUseCase struct {
	git       workspace.Git
	templates workspace.Templates
	skillDirs workspace.SkillDirs
	store     workspace.Store
}

// NewInitWorkspaceUseCase returns the use case over git, templates, skillDirs
// and store.
func NewInitWorkspaceUseCase(git workspace.Git, templates workspace.Templates, skillDirs workspace.SkillDirs, store workspace.Store) InitWorkspaceUseCase {
	return InitWorkspaceUseCase{git, templates, skillDirs, store}
}

// Execute provisions the workspace of the repository holding dir. It returns
// the repository root and warnings about local files it preserved, which it
// returns on failure too.
func (u InitWorkspaceUseCase) Execute(dir string) (root string, warnings []string, err error) {
	record := func(format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}
	repo, err := u.git.Detect(dir)
	if err != nil {
		return "", warnings, err
	}
	if err := u.prepareProvisioning(repo); err != nil {
		return "", warnings, fmt.Errorf("cannot provision local AI workspace: %w", err)
	}
	if err := u.removeLegacyInstructions(repo, record); err != nil {
		return "", warnings, fmt.Errorf("remove per-repository QBS instructions: %w", err)
	}
	if err := u.provisionWorkspace(repo.Root, record); err != nil {
		return "", warnings, fmt.Errorf("initialize local AI workspace after Git excludes were configured: %w; existing exclude changes and any files already provisioned remain", err)
	}
	return repo.Root, warnings, nil
}

func (u InitWorkspaceUseCase) prepareProvisioning(repo workspace.Repository) error {
	tracked, err := u.git.Tracked(repo.Root, provisionedPathspecs...)
	if err != nil {
		return fmt.Errorf("inspect tracked local AI paths: %w", err)
	}
	if len(tracked) > 0 {
		return fmt.Errorf("local AI files must be untracked, but Git already tracks: %s", strings.Join(tracked, ", "))
	}
	if err := u.validateProvisioningTargets(repo.Root); err != nil {
		return err
	}
	if err := u.updateExcludeFile(filepath.Join(repo.CommonDir, "info", "exclude")); err != nil {
		return fmt.Errorf("configure Git excludes: %w", err)
	}
	return nil
}

func (u InitWorkspaceUseCase) provisionWorkspace(root string, record warn) error {
	if err := u.provisionEngineeringConfig(root, record); err != nil {
		return err
	}
	for _, name := range contextDirectories {
		if err := u.store.MkdirAll(filepath.Join(root, name)); err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
	}
	return nil
}

func (u InitWorkspaceUseCase) provisionEngineeringConfig(root string, record warn) error {
	for _, name := range []string{"backlog.md", "domain.md", "issue-tracker.md"} {
		data, err := u.engineeringTemplate(name)
		if err != nil {
			return err
		}
		if err := u.writeIfAbsent(filepath.Join(root, "docs", "agents", name), data, record); err != nil {
			return fmt.Errorf("provision docs/agents/%s: %w", name, err)
		}
	}
	hasTriage, err := u.hasTriageSkill(root)
	if err != nil {
		return err
	}
	if hasTriage {
		data, err := u.templates.Read("docs/agents/triage.md")
		if err != nil {
			return err
		}
		if err := u.writeIfAbsent(filepath.Join(root, "docs", "agents", "triage.md"), data, record); err != nil {
			return fmt.Errorf("provision docs/agents/triage.md: %w", err)
		}
	}
	return nil
}

func (u InitWorkspaceUseCase) engineeringTemplate(name string) ([]byte, error) {
	if name == "issue-tracker.md" {
		name = "issue-tracker-local.md"
	}
	return u.templates.Read("docs/agents/" + name)
}

func (u InitWorkspaceUseCase) hasTriageSkill(root string) (bool, error) {
	var skillRoots []string
	for _, base := range projectSkillDirectories {
		skillRoots = append(skillRoots, filepath.Join(root, base))
	}

	catalog, targets, err := u.skillDirs.Dirs()
	if err != nil {
		return false, fmt.Errorf("resolve global skill locations: %w", err)
	}
	skillRoots = append(skillRoots, catalog)
	skillRoots = append(skillRoots, targets...)

	for _, base := range skillRoots {
		info, err := u.store.Stat(filepath.Join(base, "triage", "SKILL.md"))
		if err == nil && info.Mode().IsRegular() {
			return true, nil
		}
	}
	return false, nil
}

func (u InitWorkspaceUseCase) updateExcludeFile(path string) error {
	data, err := u.store.Read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content, changed := workspace.AddExcludes(string(data))
	if !changed {
		return nil
	}
	return u.store.Write(path, []byte(content))
}

// validateProvisioningTargets checks every path that provisioning may need
// before any exclude or file changes are made. Harness-native agent and skill
// directories are not provisioning targets.
func (u InitWorkspaceUseCase) validateProvisioningTargets(root string) error {
	for _, name := range append([]string{".backlog"}, contextDirectories...) {
		if err := u.validateContextDirectory(filepath.Join(root, name)); err != nil {
			return err
		}
	}
	if err := u.validateTarget(filepath.Join(root, "docs", "agents"), true); err != nil {
		return err
	}
	for _, name := range []string{"backlog.md", "domain.md", "issue-tracker.md", "triage.md"} {
		if err := u.validateTarget(filepath.Join(root, "docs", "agents", name), false); err != nil {
			return err
		}
	}
	for _, base := range []string{".claude/agents", ".codex/agents", ".opencode/agents"} {
		if err := u.validateTarget(filepath.Join(root, filepath.FromSlash(base)), true); err != nil {
			return err
		}
	}
	return nil
}

// validateContextDirectory accepts a link to a directory, and what
// validateTarget accepts as a directory.
func (u InitWorkspaceUseCase) validateContextDirectory(path string) error {
	info, err := u.store.Lstat(path)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return u.validateTarget(path, true)
	}
	info, err = u.store.Stat(path)
	if err != nil {
		return fmt.Errorf("follow the link %s: %w", path, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s links to a file, but a directory is required", path)
	}
	return nil
}

// validateTarget accepts a missing path, or a directory when dir is true and
// a regular file otherwise.
func (u InitWorkspaceUseCase) validateTarget(path string, dir bool) error {
	info, err := u.store.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect %s: %w", path, err)
	}
	switch {
	case dir && !info.IsDir():
		return fmt.Errorf("%s is not a directory, but a directory is required", path)
	case !dir && !info.Mode().IsRegular():
		return fmt.Errorf("%s is not a regular file, but a file is required", path)
	}
	return nil
}

func (u InitWorkspaceUseCase) writeIfAbsent(path string, data []byte, record warn) error {
	existing, err := u.store.Read(path)
	if err == nil {
		if !bytes.Equal(existing, data) {
			record("preserving existing local file %s", path)
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return u.store.Write(path, data)
}

// removeLegacyInstructions deletes per-repository instruction files that are
// exact copies of what an older QBS version wrote, and drops their Git exclude
// entries once no file remains to hide. Edited copies are preserved with a
// warning so no user change is lost.
func (u InitWorkspaceUseCase) removeLegacyInstructions(repo workspace.Repository, record warn) error {
	var names []string
	for _, file := range workspace.LegacyFiles {
		names = append(names, file.Name)
	}
	tracked, err := u.git.Tracked(repo.Root, names...)
	if err != nil {
		return fmt.Errorf("inspect tracked instruction files: %w", err)
	}
	var gone []string
	for _, file := range workspace.LegacyFiles {
		if slices.Contains(tracked, file.Name) {
			continue
		}
		path := filepath.Join(repo.Root, file.Name)
		info, err := u.store.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			gone = append(gone, file.Name)
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := u.store.Read(path)
		if err != nil {
			return err
		}
		switch workspace.Judge(data, u.written(file)) {
		case workspace.Untouched:
			if err := u.store.Remove(path); err != nil {
				return err
			}
			gone = append(gone, file.Name)
		case workspace.Edited:
			record("preserving edited QBS file %s; shared instructions now come from qbs sync, so remove it once your changes are elsewhere", path)
		}
	}
	return u.removeExcludeEntries(filepath.Join(repo.CommonDir, "info", "exclude"), gone)
}

// written returns what older versions wrote to file, leaving out a template
// that cannot be read.
func (u InitWorkspaceUseCase) written(file workspace.LegacyFile) [][]byte {
	var written [][]byte
	for _, name := range file.Templates {
		if data, err := u.templates.Read(name); err == nil {
			written = append(written, data)
		}
	}
	return written
}

func (u InitWorkspaceUseCase) removeExcludeEntries(path string, entries []string) error {
	data, err := u.store.Read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	content, changed := workspace.RemoveExcludes(string(data), entries)
	if !changed {
		return nil
	}
	return u.store.Write(path, []byte(content))
}
