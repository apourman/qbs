package usecases

import (
	"fmt"
	"path/filepath"

	workspace "github.com/apourman/qbs/core/workspace/domain"
)

// FindBacklogUseCase finds the backlog that a repository's worktrees share
// with its primary checkout.
type FindBacklogUseCase struct {
	git       workspace.Git
	store     workspace.Store
	findNotes workspace.FindNotes
}

// NewFindBacklogUseCase returns the use case over git, store and findNotes.
func NewFindBacklogUseCase(git workspace.Git, store workspace.Store, findNotes workspace.FindNotes) FindBacklogUseCase {
	return FindBacklogUseCase{git, store, findNotes}
}

// Execute returns the primary checkout's root and the folder of its backlog's items, for
// the repository holding dir.
func (u FindBacklogUseCase) Execute(dir string) (root, items string, err error) {
	repo, err := u.git.Detect(dir)
	if err != nil {
		return "", "", err
	}
	root = repo.PrimaryRoot()
	notes, err := u.findNotes.Execute(root)
	if err != nil {
		return "", "", err
	}
	backlog := notes.Folders["backlog"]
	if !backlog.There {
		return "", "", fmt.Errorf("no backlog in %s; run qbs init first", root)
	}
	items = filepath.Join(backlog.Path, "items")
	return root, items, u.store.MkdirAll(items)
}
