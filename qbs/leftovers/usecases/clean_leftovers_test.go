package usecases_test

import (
	"errors"
	"slices"
	"testing"

	leftovers "github.com/apourman/qbs/qbs/leftovers/domain"
	"github.com/apourman/qbs/qbs/leftovers/usecases"
)

// fakeStore holds idle folders and records what is removed. Removing "stuck"
// fails.
type fakeStore struct {
	folders []leftovers.Folder
	removed []string
}

func (s *fakeStore) Folders() ([]string, error) {
	var paths []string
	for _, folder := range s.folders {
		paths = append(paths, folder.Path)
	}
	return paths, nil
}

func (s *fakeStore) Inspect(path string) leftovers.Folder {
	return s.folders[slices.IndexFunc(s.folders, func(f leftovers.Folder) bool { return f.Path == path })]
}

func (s *fakeStore) RemoveDirectory(path string) error {
	if path == "stuck" {
		return errors.New("denied")
	}
	s.removed = append(s.removed, "directory "+path)
	return nil
}

func (s *fakeStore) RemoveWorktree(path string) error {
	s.removed = append(s.removed, "worktree "+path)
	return nil
}

func TestCleanLeftovers(t *testing.T) {
	folders := []leftovers.Folder{
		{Path: "a", OnBranch: true, Build: []leftovers.Build{{Path: "stuck"}, {Path: "a/target"}}},
		{Path: "b", Unlisted: true},
		{Path: "c", OnBranch: true},
	}
	for apply, want := range map[bool][]string{
		false: nil,
		true:  {"directory a/target", "directory b", "worktree c"},
	} {
		store := &fakeStore{folders: folders}
		found, err := usecases.NewCleanLeftoversUseCase(store).Execute(usecases.CleanLeftoversInput{Apply: apply})
		if err != nil || !slices.Equal(store.removed, want) {
			t.Errorf("apply %v removed %q, %v, want %q", apply, store.removed, err, want)
		}
		if apply && found[0].Kept != "its build output could not be removed" {
			t.Errorf("the worktree with stuck build output: %q", found[0].Kept)
		}
	}
}
