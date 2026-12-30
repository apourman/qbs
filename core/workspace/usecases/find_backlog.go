package usecases

import (
	"fmt"
	"path/filepath"

	workspace "github.com/apourman/qbs/core/workspace/domain"
)

// FindBacklogUseCase finds the backlog that a repository's worktrees share
// with its primary checkout.
type FindBacklogUseCase struct {
	git   workspace.Git
	store workspace.Store
}

// NewFindBacklogUseCase returns the use case over git and store.
func NewFindBacklogUseCase(git workspace.Git, store workspace.Store) FindBacklogUseCase {
	return FindBacklogUseCase{git, store}
}

// Execute returns the primary checkout's root and its .backlog/items, for the
// repository holding dir.
func (u FindBacklogUseCase) Execute(dir string) (root, items string, err error) {
	repo, err := u.git.Detect(dir)
	if err != nil {
		return "", "", err
	}
	root = repo.PrimaryRoot()
	if info, err := u.store.Stat(filepath.Join(root, ".backlog")); err != nil || !info.IsDir() {
		return "", "", fmt.Errorf("no backlog in %s; run qbs init first", root)
	}
	items = filepath.Join(root, ".backlog", "items")
	return root, items, u.store.MkdirAll(items)
}
