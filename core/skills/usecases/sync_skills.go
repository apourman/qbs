package usecases

import skills "github.com/apourman/qbs/core/skills/domain"

// SyncSkillsResult counts the copies a sync made and skipped, and the targets
// it copied to.
type SyncSkillsResult struct {
	Copied  int
	Skipped int
	Targets int
}

// SyncSkillsUseCase installs the built-in skills and copies the catalog to
// every target.
type SyncSkillsUseCase struct {
	dirs     skills.SkillDirs
	store    skills.Store
	builtins skills.Builtins
}

// NewSyncSkillsUseCase returns the use case over dirs, store and builtins.
func NewSyncSkillsUseCase(dirs skills.SkillDirs, store skills.Store, builtins skills.Builtins) SyncSkillsUseCase {
	return SyncSkillsUseCase{dirs, store, builtins}
}

// Execute installs the built-in skills into the catalog, then copies every
// catalog skill to each target. confirm asks about a user's copy there; nil
// refuses to replace it.
func (u SyncSkillsUseCase) Execute(confirm skills.ConfirmReplacement) (SyncSkillsResult, error) {
	catalog, err := skills.OpenCatalog(u.dirs, u.store)
	if err != nil {
		return SyncSkillsResult{}, err
	}
	if err := catalog.InstallBuiltins(u.builtins); err != nil {
		return SyncSkillsResult{}, err
	}
	names, err := u.store.List(catalog.Root)
	if err != nil {
		return SyncSkillsResult{}, err
	}
	skipped := 0
	if ask := confirm; ask != nil {
		confirm = func(name, target string) (bool, error) {
			replace, err := ask(name, target)
			if err == nil && !replace {
				skipped++
			}
			return replace, err
		}
	}
	if err := catalog.CopyToTargets(names, false, confirm); err != nil {
		return SyncSkillsResult{}, err
	}
	return SyncSkillsResult{Copied: len(names)*len(catalog.Targets) - skipped, Skipped: skipped, Targets: len(catalog.Targets)}, nil
}
