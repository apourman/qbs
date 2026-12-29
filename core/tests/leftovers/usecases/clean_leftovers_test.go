package usecases_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	leftovers "github.com/apourman/qbs/core/leftovers/domain"
	"github.com/apourman/qbs/core/leftovers/usecases"
)

// fakeStore holds idle folders and records what is removed. Removing "stuck" or
// "refused" fails.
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
	if path == "refused" {
		return errors.New("contains modified files")
	}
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

// Deleting a temp folder deletes the worktrees in it, past any reason to keep
// them and any refusal of Git.
func TestCleanKeepsATempFolderWithAWorktreeThatIsStillThere(t *testing.T) {
	busy := time.Now()
	for name, test := range map[string]struct {
		session leftovers.Folder
		want    []string
	}{
		"both go":              {leftovers.Folder{Worktrees: []leftovers.Folder{{Path: "wt", OnBranch: true}}}, []string{"worktree wt", "directory s"}},
		"the worktree may not": {leftovers.Folder{Worktrees: []leftovers.Folder{{Path: "wt", Locked: true}, {Path: "wt2", OnBranch: true}}}, []string{"worktree wt2"}},
		"Git refuses":          {leftovers.Folder{Worktrees: []leftovers.Folder{{Path: "refused", OnBranch: true}}}, nil},
		"the folder is busy":   {leftovers.Folder{Changed: busy, Worktrees: []leftovers.Folder{{Path: "wt", OnBranch: true, Build: []leftovers.Build{{Path: "wt/target"}}}}}, nil},
	} {
		test.session.Path, test.session.Session = "s", true
		store := &fakeStore{folders: []leftovers.Folder{test.session}}
		if _, err := usecases.NewCleanLeftoversUseCase(store).Execute(usecases.CleanLeftoversInput{Apply: true}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(store.removed, test.want) {
			t.Errorf("%s: removed %q, want %q", name, store.removed, test.want)
		}
	}
}
