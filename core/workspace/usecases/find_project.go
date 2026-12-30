package usecases

import workspace "github.com/apourman/qbs/core/workspace/domain"

// FindProjectUseCase finds the project a folder is in.
type FindProjectUseCase struct{ git workspace.Git }

// NewFindProjectUseCase returns the use case over git.
func NewFindProjectUseCase(git workspace.Git) FindProjectUseCase { return FindProjectUseCase{git} }

// Execute returns the root of the primary checkout of the repository holding dir.
func (u FindProjectUseCase) Execute(dir string) (root string, err error) {
	repo, err := u.git.Detect(dir)
	if err != nil {
		return "", err
	}
	return repo.PrimaryRoot(), nil
}
