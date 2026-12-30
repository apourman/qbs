package usecases

import skills "github.com/apourman/qbs/core/skills/domain"

// RemoveSkillUseCase takes a skill out of the catalog.
type RemoveSkillUseCase struct {
	dirs  skills.SkillDirs
	store skills.Store
}

// NewRemoveSkillUseCase returns the use case over dirs and store.
func NewRemoveSkillUseCase(dirs skills.SkillDirs, store skills.Store) RemoveSkillUseCase {
	return RemoveSkillUseCase{dirs, store}
}

// Execute deletes the catalog skill name and the copies qbs manages in each
// target. A copy that the user changed stays there.
func (u RemoveSkillUseCase) Execute(name string) error {
	catalog, err := skills.OpenCatalog(u.dirs, u.store)
	if err != nil {
		return err
	}
	return catalog.Remove(name)
}
