// Package usecases holds the use case that cleans up after old sessions.
package usecases

import (
	"slices"
	"time"

	leftovers "github.com/apourman/qbs/core/leftovers/domain"
)

// CleanLeftoversInput says whether to remove what may go, or only list it.
type CleanLeftoversInput struct{ Apply bool }

// Leftover is one worktree, unlisted folder, build output directory or session
// temp folder.
type Leftover struct {
	Path string
	// Size leaves out the folder's build output, and the worktrees in a temp
	// folder, which have their own Leftovers.
	Size int64
	// Kept says why it stays, or is "" when it may go.
	Kept string
	// Err is why removing it failed.
	Err error
}

// CleanLeftoversUseCase lists what old sessions left, and removes what may go.
type CleanLeftoversUseCase struct{ store leftovers.Store }

// NewCleanLeftoversUseCase returns the use case for the repository in store.
func NewCleanLeftoversUseCase(store leftovers.Store) CleanLeftoversUseCase {
	return CleanLeftoversUseCase{store}
}

// Execute returns each folder followed by the worktrees and build output in it.
// A removal that fails is in its Leftover, and the rest go on.
func (u CleanLeftoversUseCase) Execute(input CleanLeftoversInput) ([]Leftover, error) {
	paths, err := u.store.Folders()
	if err != nil {
		return nil, err
	}
	slices.Sort(paths)
	var found []Leftover
	for _, path := range paths {
		// Each folder is removed right after it is checked, so nothing has
		// time to change in between.
		found = append(found, u.clean(u.store.Inspect(path), input.Apply)...)
	}
	return found, nil
}

func (u CleanLeftoversUseCase) clean(folder leftovers.Folder, apply bool) []Leftover {
	now := time.Now()
	var parts []Leftover
	for _, worktree := range folder.Worktrees {
		worktree.Held = folder.KeepAll(now)
		cleaned := u.clean(worktree, apply)
		if cleaned[0].Kept != "" || cleaned[0].Err != nil {
			folder.Stays = worktree.Path
		}
		parts = append(parts, cleaned...)
	}
	for _, build := range folder.Build {
		left := Leftover{Path: build.Path, Size: build.Size, Kept: folder.KeepBuild(build, now)}
		if apply && left.Kept == "" {
			left.Err = u.store.RemoveDirectory(build.Path)
		}
		folder.BuildFailed = folder.BuildFailed || left.Err != nil
		parts = append(parts, left)
	}
	whole := Leftover{Path: folder.Path, Size: folder.Size, Kept: folder.Keep(now)}
	if apply && whole.Kept == "" {
		if folder.Unlisted || folder.Session {
			whole.Err = u.store.RemoveDirectory(folder.Path)
		} else {
			whole.Err = u.store.RemoveWorktree(folder.Path)
		}
	}
	return append([]Leftover{whole}, parts...)
}
