// Package usecases holds the use cases for a repository's local AI workspace
// and the user's harnesses: provisioning the workspace, finding the backlog a
// repository's worktrees share, and installing the shared QBS instructions
// where each harness reads them.
package usecases

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
	workspace "github.com/apourman/qbs/core/workspace/domain"
)

// warn records a warning about a local file the use case preserved.
type warn func(format string, args ...any)

// InitWorkspaceUseCase provisions a repository's local AI workspace.
type InitWorkspaceUseCase struct {
	git       workspace.Git
	templates workspace.Templates
	skillDirs workspace.SkillDirs
	store     workspace.Store
	findNotes workspace.FindNotes
}

// NewInitWorkspaceUseCase returns the use case over git, templates, skillDirs,
// store and findNotes.
func NewInitWorkspaceUseCase(git workspace.Git, templates workspace.Templates, skillDirs workspace.SkillDirs, store workspace.Store, findNotes workspace.FindNotes) InitWorkspaceUseCase {
	return InitWorkspaceUseCase{git, templates, skillDirs, store, findNotes}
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
	folders, err := u.noteFolders(repo)
	if err != nil {
		return "", warnings, err
	}
	if err := u.prepareProvisioning(repo, folders); err != nil {
		return "", warnings, fmt.Errorf("cannot provision local AI workspace: %w", err)
	}
	if err := u.removeLegacyInstructions(repo, record); err != nil {
		return "", warnings, fmt.Errorf("remove per-repository QBS instructions: %w", err)
	}
	if err := u.provisionWorkspace(repo.Root, folders, record); err != nil {
		return "", warnings, fmt.Errorf("initialize local AI workspace after Git excludes were configured: %w; existing exclude changes and any files already provisioned remain", err)
	}
	return repo.Root, warnings, nil
}

// noteFolders returns where the folders for the repository's notes go. Beside the code, each
// worktree gets its own, which may be a link or a Windows junction to one elsewhere.
func (u InitWorkspaceUseCase) noteFolders(repo workspace.Repository) (map[string]string, error) {
	notes, err := u.findNotes.Execute(repo.PrimaryRoot())
	if err != nil {
		return nil, err
	}
	// Notes that are where they were last may have been on a disk that is not connected now,
	// and making their folders would fill its place.
	if notes.Apart {
		if _, err := u.store.Stat(filepath.Dir(notes.Dir)); errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("the notes folder %s is not there; if it is on a disk that is not connected, connect it", filepath.Dir(notes.Dir))
		}
	}
	folders := map[string]string{}
	for _, name := range shared.NoteFolders {
		if notes.Apart {
			folders[name] = notes.Folders[name].Path
		} else {
			folders[name] = filepath.Join(repo.Root, "."+name)
		}
	}
	return folders, nil
}

func (u InitWorkspaceUseCase) prepareProvisioning(repo workspace.Repository, folders map[string]string) error {
	docs, err := u.validateProvisioningTargets(repo.Root, folders)
	if err != nil {
		return err
	}
	// Git does not follow a docs link, so it sees the guides where they are.
	var guides []string
	if docs != "" {
		guides = workspace.GuidesIn(docs)
	}
	tracked, err := u.git.Tracked(repo.Root, append(guides, workspace.ProvisionedPathspecs...)...)
	if err != nil {
		return fmt.Errorf("inspect tracked local AI paths: %w", err)
	}
	inner := u.innerRepository(repo, cmp.Or(docs, "docs"))
	if inner != nil {
		theirs, err := u.git.Tracked(filepath.Join(repo.Root, filepath.FromSlash(inner.at)), inner.guides...)
		if err != nil {
			return fmt.Errorf("inspect tracked local AI paths in %s: %w", inner.at, err)
		}
		for _, name := range theirs {
			tracked = append(tracked, path.Join(inner.at, name))
		}
	}
	if len(tracked) > 0 {
		return fmt.Errorf("local AI files must be untracked, but Git already tracks: %s", strings.Join(tracked, ", "))
	}
	if err := u.editExcludes(filepath.Join(repo.CommonDir, "info", "exclude"), func(content string) (string, bool) {
		return workspace.AddExcludes(content, workspace.ExactExcludes(guides)...)
	}); err != nil {
		return fmt.Errorf("configure Git excludes: %w", err)
	}
	if inner == nil {
		return nil
	}
	if err := u.editExcludes(inner.exclude, func(content string) (string, bool) {
		return workspace.AddEntries(content, workspace.ExactExcludes(inner.guides))
	}); err != nil {
		return fmt.Errorf("configure Git excludes of %s: %w", inner.at, err)
	}
	return nil
}

// innerRepository is a repository inside the one being provisioned that holds
// the guides, such as a submodule.
type innerRepository struct {
	// at is its folder from the outer root, with slashes.
	at string
	// guides are from that folder, with slashes.
	guides []string
	// exclude is its Git exclude file.
	exclude string
}

// innerRepository finds the repository below repo's root that holds docs, the
// real docs folder from that root. It returns nil when there is none, and when
// writing its exclude file could write outside repo.
func (u InitWorkspaceUseCase) innerRepository(repo workspace.Repository, docs string) *innerRepository {
	// A submodule, or a repository cloned inside this one, has .git in its
	// folder. Git is asked only there, since it can also take an ordinary folder
	// for a bare repository.
	at := docs
	for ; at != "."; at = path.Dir(at) {
		if _, err := u.store.Lstat(filepath.Join(repo.Root, filepath.FromSlash(at), ".git")); err == nil {
			break
		}
	}
	if at == "." {
		return nil
	}
	root := filepath.Join(repo.Root, filepath.FromSlash(at))
	found, err := u.git.Detect(root)
	if err != nil {
		return nil
	}
	// A .git that is no repository's leaves Git answering for one further up.
	if rel, err := filepath.Rel(root, found.Root); err != nil || rel != "." {
		return nil
	}
	gitDir, err := u.store.Resolve(found.CommonDir)
	if err != nil {
		return nil
	}
	// A worktree of repo itself shares its exclude file, where entries from that
	// folder would also hide files at the root of repo's other worktrees.
	common, err := u.store.Resolve(repo.CommonDir)
	if err != nil {
		return nil
	}
	// Rel fails between two Windows drives, which are then two folders.
	if rel, err := filepath.Rel(common, gitDir); err == nil && rel == "." {
		return nil
	}
	exclude := filepath.Join(gitDir, "info", "exclude")
	if !u.writesWithin(repo.Root, exclude) && !u.writesWithin(repo.CommonDir, exclude) {
		return nil
	}
	guides := workspace.GuidesIn(strings.TrimPrefix(strings.TrimPrefix(docs, at), "/"))
	return &innerRepository{at, guides, exclude}
}

// writesWithin reports whether file is below dir with no link or junction on
// the way, so that writing it changes nothing outside dir.
func (u InitWorkspaceUseCase) writesWithin(dir, file string) bool {
	dir, err := u.store.Resolve(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(dir, file)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	for part := rel; part != "."; part = filepath.Dir(part) {
		if u.validateTarget(filepath.Join(dir, part), part != rel) != nil {
			return false
		}
	}
	return true
}

func (u InitWorkspaceUseCase) provisionWorkspace(root string, folders map[string]string, record warn) error {
	if err := u.provisionEngineeringConfig(root, record); err != nil {
		return err
	}
	for _, name := range shared.NoteFolders {
		folder := folders[name]
		if name == "backlog" {
			folder = filepath.Join(folder, "items")
		}
		if err := u.store.MkdirAll(folder); err != nil {
			return fmt.Errorf("create %s: %w", folder, err)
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
	for _, base := range workspace.ProjectSkillDirectories {
		skillRoots = append(skillRoots, filepath.Join(root, base))
	}

	catalog, targets, err := u.skillDirs.Dirs()
	if err != nil {
		return false, fmt.Errorf("resolve global skill locations: %w", err)
	}
	skillRoots = append(append(skillRoots, catalog), targets...)

	for _, base := range skillRoots {
		info, err := u.store.Stat(filepath.Join(base, "triage", "SKILL.md"))
		if err == nil && info.Mode().IsRegular() {
			return true, nil
		}
	}
	return false, nil
}

// validateProvisioningTargets checks every path that provisioning may need
// before any exclude or file changes are made. Harness-native agent and skill
// directories are not provisioning targets. It returns what validateDocs does.
func (u InitWorkspaceUseCase) validateProvisioningTargets(root string, folders map[string]string) (docs string, err error) {
	for _, name := range shared.NoteFolders {
		if err := u.validateLinkableDirectory(folders[name]); err != nil {
			return "", err
		}
	}
	if err := u.validateLinkableDirectory(filepath.Join(folders["backlog"], "items")); err != nil {
		return "", err
	}
	if docs, err = u.validateDocs(root); err != nil {
		return "", err
	}
	if err := u.validateTarget(filepath.Join(root, "docs", "agents"), true); err != nil {
		return "", err
	}
	for _, name := range workspace.Guides {
		if err := u.validateTarget(filepath.Join(root, "docs", "agents", name), false); err != nil {
			return "", err
		}
	}
	for _, base := range []string{".claude/agents", ".codex/agents", ".opencode/agents"} {
		if err := u.validateTarget(filepath.Join(root, filepath.FromSlash(base)), true); err != nil {
			return "", err
		}
	}
	return docs, nil
}

// validateDocs accepts what validateTarget accepts as a directory, and a link
// to a directory inside the repository, since provisioning writes below docs.
// For a link it returns where that directory is, as followWithin does.
func (u InitWorkspaceUseCase) validateDocs(root string) (target string, err error) {
	docs := filepath.Join(root, "docs")
	info, err := u.store.Lstat(docs)
	if err == nil && info.Mode()&fs.ModeSymlink != 0 {
		target, err = u.followWithin(root, docs)
	} else {
		err = u.validateTarget(docs, true)
	}
	if err != nil {
		return "", fmt.Errorf("%w; make docs a folder in the repository, or a symbolic link to one inside it, then run qbs init again", err)
	}
	return target, nil
}

// followWithin accepts a link at path to a directory under root, with every
// link on the way to either followed, and returns where that directory is from
// root, with slashes.
func (u InitWorkspaceUseCase) followWithin(root, path string) (string, error) {
	if err := u.validateLinkableDirectory(path); err != nil {
		return "", err
	}
	target, err := u.store.Resolve(path)
	if err != nil {
		return "", fmt.Errorf("follow the link %s: %w", path, err)
	}
	// Windows may take a ".." in a link off the text before it follows the links
	// in it, so Resolve can name another folder than the one the link opens.
	same, err := u.store.SameFile(path, target)
	if err != nil {
		return "", fmt.Errorf("follow the link %s: %w", path, err)
	}
	if !same {
		return "", fmt.Errorf("%s leads out of the repository", path)
	}
	// On Windows, Resolve stops at a junction the link ends on, so it cannot
	// say where that leads.
	if err := u.validateTarget(target, true); err != nil {
		return "", err
	}
	root, err = u.store.Resolve(root)
	if err != nil {
		return "", fmt.Errorf("resolve the repository root: %w", err)
	}
	if !workspace.Within(root, target) {
		return "", fmt.Errorf("%s leads out of the repository, to %s", path, target)
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", err
	}
	if !workspace.Excludable(rel) {
		return "", fmt.Errorf("%s leads to a folder with a line break in its name, which Git's exclude file cannot hold", path)
	}
	return filepath.ToSlash(rel), nil
}

// validateLinkableDirectory accepts a link to a directory, which on Windows
// may be a junction, and what validateTarget accepts as a directory.
func (u InitWorkspaceUseCase) validateLinkableDirectory(path string) error {
	info, err := u.store.Lstat(path)
	// Go reports a junction as irregular, not as a symbolic link.
	if err != nil || info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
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
	return u.editExcludes(filepath.Join(repo.CommonDir, "info", "exclude"), func(content string) (string, bool) {
		return workspace.RemoveExcludes(content, gone)
	})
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

// editExcludes rewrites the Git exclude file at path, reading a missing one as
// empty, and writes only when edit changes it.
func (u InitWorkspaceUseCase) editExcludes(path string, edit func(string) (string, bool)) error {
	data, err := u.store.Read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content, changed := edit(string(data))
	if !changed {
		return nil
	}
	return u.store.Write(path, []byte(content))
}
