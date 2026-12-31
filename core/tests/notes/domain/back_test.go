package domain_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
)

func TestWhatOfABranchComesBack(t *testing.T) {
	for path, loose := range map[string]bool{
		"specs/shop/spec.md": false, "memory/a.md": false, "loose/idea.md": true, "loose/Loose notes/specs/idea.md": true, "loose/recipes/bread.md": true,
	} {
		if !notes.ComesBack(path, loose) || notes.ComesBack(path, !loose) {
			t.Errorf("%s does not come back, or to another place too", path)
		}
	}
	for _, path := range []string{"specs/../../a.md", "/specs/a.md", "specs", "project.md", "hooks/a.sh", "specs/.git/config", "specs/.gitattributes"} {
		if notes.ComesBack(path, false) {
			t.Errorf("%s comes back", path)
		}
	}
	// A card among the loose notes would make its folder a project's, and say yes for it.
	for _, path := range []string{"loose/shop/project.md", "loose/shop/Project.MD", "loose/shop/memory/a.md", "loose/shop/Specs/a.md", "loose/shop/backlog/items/001.md"} {
		if notes.ComesBack(path, true) {
			t.Errorf("%s comes back", path)
		}
	}
}

func TestBranchesAndTheirProjects(t *testing.T) {
	for branch, want := range map[string]string{
		"recipe-box-0123456789ab": "recipe-box", "recipe-box-0123456789ab--3": "recipe-box", "loose-0123456789ab": notes.Loose,
		"main": "", "recipe-box": "", "a:b-0123456789ab": "", "a b-0123456789ab": "",
	} {
		if start, ok := notes.SavedOf(branch); start != want || ok != (want != "") {
			t.Errorf("%s begins with %q, %v", branch, start, ok)
		}
	}
	projects := []string{"recipe-box", "my-app", "my_app", "", "web-shop"}
	starts := []string{"Recipe-Box", "my_app", "my-app", "web.shop", "garden", notes.Loose}
	for start, want := range map[string]int{"Recipe-Box": 0, "my-app": 1, "my_app": 2, notes.Loose: 3, "web.shop": 4, "garden": -1} {
		if at := notes.OwnerOf(projects, starts, start); at != want {
			t.Errorf("the notes of %s go to %d", start, at)
		}
	}
	// my-app has notes of its own, so those of my_app are of a project whose code is not there.
	if at := notes.OwnerOf([]string{"my-app"}, []string{"my-app", "my_app"}, "my_app"); at != -1 {
		t.Errorf("the notes of another project go to %d", at)
	}
}
