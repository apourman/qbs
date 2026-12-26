// Package usecases holds the use case that cleans up after old sessions.
package usecases

import (
	"slices"
	"time"

	leftovers "github.com/apourman/qbs/qbs/leftovers/domain"
)

// CleanLeftoversInput says whether to remove what may go, or only list it.
type CleanLeftoversInput struct{ Apply bool }

// Leftover is one worktree, unlisted folder or build output directory.
type Leftover struct {
	Path string
	// Size leaves out the folder's build output, which has its own Leftover.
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

// Execute returns each folder followed by its build output. A removal that
// fails is in its Leftover, and the rest go on.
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
	whole := Leftover{Path: folder.Path, Size: folder.Size, Kept: folder.Keep(now)}
	found := []Leftover{whole}
	for _, build := range folder.Build {
		left := Leftover{Path: build.Path, Size: build.Size, Kept: folder.KeepAll(now)}
		if apply && left.Kept == "" {
			left.Err = u.store.RemoveDirectory(build.Path)
		}
		if left.Err != nil && whole.Kept == "" {
			whole.Kept = "its build output could not be removed"
		}
		found = append(found, left)
	}
	if apply && whole.Kept == "" {
		if folder.Unlisted {
			whole.Err = u.store.RemoveDirectory(folder.Path)
		} else {
			whole.Err = u.store.RemoveWorktree(folder.Path)
		}
	}
	found[0] = whole
	return found
}
