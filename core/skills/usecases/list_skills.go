package usecases

import skills "github.com/apourman/qbs/core/skills/domain"

// ListSkillsResult is what the catalog holds, where it is and where it is
// copied to.
type ListSkillsResult struct {
	Catalog string
	Targets []string
	Names   []string
}

// ListSkillsUseCase lists the catalog's skills.
type ListSkillsUseCase struct {
	dirs  skills.SkillDirs
	store skills.Store
}

// NewListSkillsUseCase returns the use case over dirs and store.
func NewListSkillsUseCase(dirs skills.SkillDirs, store skills.Store) ListSkillsUseCase {
	return ListSkillsUseCase{dirs, store}
}

// Execute returns the catalog's skill names in lexical order, with its path
// and targets.
func (u ListSkillsUseCase) Execute() (ListSkillsResult, error) {
	root, targets, err := u.dirs.Dirs()
	if err != nil {
		return ListSkillsResult{}, err
	}
	names, err := u.store.List(root)
	if err != nil {
		return ListSkillsResult{}, err
	}
	return ListSkillsResult{Catalog: root, Targets: targets, Names: names}, nil
}
