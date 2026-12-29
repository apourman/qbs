package usecases

import (
	shared "github.com/apourman/qbs/core/shared/domain"
	skills "github.com/apourman/qbs/core/skills/domain"
)

// CompareSkillsUseCase compares the installed skills with the built-in ones.
type CompareSkillsUseCase struct {
	dirs     skills.SkillDirs
	store    skills.Store
	builtins skills.Builtins
}

// NewCompareSkillsUseCase returns the use case over dirs, store and builtins.
func NewCompareSkillsUseCase(dirs skills.SkillDirs, store skills.Store, builtins skills.Builtins) CompareSkillsUseCase {
	return CompareSkillsUseCase{dirs, store, builtins}
}

// Execute changes no file.
func (u CompareSkillsUseCase) Execute() (shared.Part, error) {
	catalog, err := skills.OpenCatalog(u.dirs, u.store)
	if err != nil {
		return shared.Part{}, err
	}
	return catalog.Compare(u.builtins)
}
