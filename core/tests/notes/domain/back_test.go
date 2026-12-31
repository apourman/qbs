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
	for _, c := range []struct {
		name, start string
		same        bool
	}{{"recipe-box", "recipe-box", true}, {"Recipe-Box", "recipe-box", true}, {"my_app.web", "my-app-web", true}, {"recipe-box-2", "recipe-box", false}, {"", notes.Loose, true}, {"", "box", false}, {"box", notes.Loose, false}} {
		if same := notes.SavedAs(c.name, c.start); same != c.same {
			t.Errorf("%q and %q: %v", c.name, c.start, same)
		}
	}
}
