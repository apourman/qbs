// Package usecases holds the use cases for a repository's local AI
// workspace and the user's harnesses: Init provisions the workspace, Backlog
// finds the backlog its worktrees share, and SyncInstructions installs the
// shared QBS instructions where each harness reads them.
package usecases

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	workspace "github.com/apourman/qbs/qbs/workspace/domain"
)

// Service runs the workspace use cases against the ports qbs/cmd/qbs wires in.
type Service struct {
	// Repository finds the Git repository holding dir.
	Repository func(dir string) (workspace.Repository, error)
	// Tracked returns which of paths Git already tracks in the repository
	// at root.
	Tracked func(root string, paths ...string) ([]string, error)
	// Template reads the canonical template at name.
	Template func(name string) ([]byte, error)
	// SkillDirs returns the per-user skill catalog and the harness
	// directories it syncs to.
	SkillDirs func() (catalog string, targets []string, err error)
	// InstructionFiles returns the rules file QBS owns for Claude and the
	// shared AGENTS.md files where QBS keeps only a marked block.
	InstructionFiles func() (rules string, shared []string, err error)
	Store            workspace.Store
}

var projectSkillDirectories = []string{
	".agents/skills",
	".claude/skills",
	".opencode/skills",
}

var excludedPaths = []string{
	"context.md",
	".agents/skills/",
	".claude/agents/",
	".claude/skills/",
	".codex/agents/",
	".opencode/agents/",
	".opencode/skills/",
	// No trailing slash: each may be a link, which Git matches only without one.
	".artifacts",
	".backlog",
	".research",
	".specs",
	"docs/agents/",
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

// warn records a warning about a local file Init preserved.
type warn func(format string, args ...any)

// Init provisions the local AI workspace of the repository holding dir. It
// returns the repository root and warnings about local files it preserved,
// which it returns on failure too.
func (s Service) Init(dir string) (root string, warnings []string, err error) {
	record := func(format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}
	repo, err := s.Repository(dir)
	if err != nil {
		return "", warnings, err
	}
	if err := s.prepareProvisioning(repo); err != nil {
		return "", warnings, fmt.Errorf("cannot provision local AI workspace: %w", err)
	}
	if err := s.removeLegacyInstructions(repo, record); err != nil {
		return "", warnings, fmt.Errorf("remove per-repository QBS instructions: %w", err)
	}
	if err := s.provisionWorkspace(repo.Root, record); err != nil {
		return "", warnings, fmt.Errorf("initialize local AI workspace after Git excludes were configured: %w; existing exclude changes and any files already provisioned remain", err)
	}
	return repo.Root, warnings, nil
}

// Backlog returns the primary checkout's root and its .backlog/items, so
// linked worktrees share one backlog with it.
func (s Service) Backlog(dir string) (root, items string, err error) {
	repo, err := s.Repository(dir)
	if err != nil {
		return "", "", err
	}
	root = repo.Root
	if filepath.Base(repo.CommonDir) == ".git" {
		root = filepath.Dir(repo.CommonDir)
	}
	if info, err := s.Store.Stat(filepath.Join(root, ".backlog")); err != nil || !info.IsDir() {
		return "", "", fmt.Errorf("no backlog in %s; run qbs init first", root)
	}
	items = filepath.Join(root, ".backlog", "items")
	return root, items, s.Store.MkdirAll(items)
}

func (s Service) prepareProvisioning(repo workspace.Repository) error {
	tracked, err := s.Tracked(repo.Root, provisionedPathspecs...)
	if err != nil {
		return fmt.Errorf("inspect tracked local AI paths: %w", err)
	}
	if len(tracked) > 0 {
		return fmt.Errorf("local AI files must be untracked, but Git already tracks: %s", strings.Join(tracked, ", "))
	}
	if err := s.validateProvisioningTargets(repo.Root); err != nil {
		return err
	}
	if err := s.updateExcludeFile(filepath.Join(repo.CommonDir, "info", "exclude")); err != nil {
		return fmt.Errorf("configure Git excludes: %w", err)
	}
	return nil
}

func (s Service) provisionWorkspace(root string, record warn) error {
	if err := s.provisionEngineeringConfig(root, record); err != nil {
		return err
	}
	for _, name := range contextDirectories {
		if err := s.Store.MkdirAll(filepath.Join(root, name)); err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
	}
	return nil
}

func (s Service) provisionEngineeringConfig(root string, record warn) error {
	for _, name := range []string{"backlog.md", "domain.md", "issue-tracker.md"} {
		data, err := s.engineeringTemplate(name)
		if err != nil {
			return err
		}
		if err := s.writeIfAbsent(filepath.Join(root, "docs", "agents", name), data, record); err != nil {
			return fmt.Errorf("provision docs/agents/%s: %w", name, err)
		}
	}
	hasTriage, err := s.hasTriageSkill(root)
	if err != nil {
		return err
	}
	if hasTriage {
		data, err := s.Template("docs/agents/triage.md")
		if err != nil {
			return err
		}
		if err := s.writeIfAbsent(filepath.Join(root, "docs", "agents", "triage.md"), data, record); err != nil {
			return fmt.Errorf("provision docs/agents/triage.md: %w", err)
		}
	}
	return nil
}

func (s Service) engineeringTemplate(name string) ([]byte, error) {
	if name == "issue-tracker.md" {
		name = "issue-tracker-local.md"
	}
	return s.Template("docs/agents/" + name)
}

func (s Service) hasTriageSkill(root string) (bool, error) {
	var skillRoots []string
	for _, base := range projectSkillDirectories {
		skillRoots = append(skillRoots, filepath.Join(root, base))
	}

	catalog, targets, err := s.SkillDirs()
	if err != nil {
		return false, fmt.Errorf("resolve global skill locations: %w", err)
	}
	skillRoots = append(skillRoots, catalog)
	skillRoots = append(skillRoots, targets...)

	for _, base := range skillRoots {
		info, err := s.Store.Stat(filepath.Join(base, "triage", "SKILL.md"))
		if err == nil && info.Mode().IsRegular() {
			return true, nil
		}
	}
	return false, nil
}

func (s Service) updateExcludeFile(path string) error {
	data, err := s.Store.Read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content := string(data)
	seen := make(map[string]bool)
	for _, line := range strings.Split(content, "\n") {
		seen[strings.TrimSpace(line)] = true
	}
	var missing []string
	for _, entry := range excludedPaths {
		if !seen[entry] {
			missing = append(missing, entry)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += strings.Join(missing, "\n") + "\n"
	return s.Store.Write(path, []byte(content))
}

// validateProvisioningTargets checks every path that provisioning may need
// before any exclude or file changes are made. Harness-native agent and skill
// directories are not provisioning targets.
func (s Service) validateProvisioningTargets(root string) error {
	for _, name := range append([]string{".backlog"}, contextDirectories...) {
		if err := s.validateContextDirectory(filepath.Join(root, name)); err != nil {
			return err
		}
	}
	if err := s.validateTarget(filepath.Join(root, "docs", "agents"), true); err != nil {
		return err
	}
	for _, name := range []string{"backlog.md", "domain.md", "issue-tracker.md", "triage.md"} {
		if err := s.validateTarget(filepath.Join(root, "docs", "agents", name), false); err != nil {
			return err
		}
	}
	for _, base := range []string{".claude/agents", ".codex/agents", ".opencode/agents"} {
		if err := s.validateTarget(filepath.Join(root, filepath.FromSlash(base)), true); err != nil {
			return err
		}
	}
	return nil
}

// validateContextDirectory accepts a link to a directory, and what
// validateTarget accepts as a directory.
func (s Service) validateContextDirectory(path string) error {
	info, err := s.Store.Lstat(path)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return s.validateTarget(path, true)
	}
	info, err = s.Store.Stat(path)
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
func (s Service) validateTarget(path string, dir bool) error {
	info, err := s.Store.Lstat(path)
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

func (s Service) writeIfAbsent(path string, data []byte, record warn) error {
	existing, err := s.Store.Read(path)
	if err == nil {
		if !bytes.Equal(existing, data) {
			record("preserving existing local file %s", path)
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.Store.Write(path, data)
}
