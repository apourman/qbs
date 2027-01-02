package domain_test

import (
	"slices"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
)

func TestWhichFilesAreLooseNotes(t *testing.T) {
	for path, want := range map[string]bool{
		"idea.md": true, "Ideas/a.md": true, "page.html": true,
		"picture.png": false, ".trash/a.md": false, "Ideas/.a.md": false, "node_modules/a.md": false,
		"Saving status.md": false, "../a.md": false, "/a.md": false,
	} {
		if notes.IsLoose(path) != want {
			t.Errorf("IsLoose(%q) = %v", path, !want)
		}
	}
	for path, want := range map[string]bool{
		"loose/idea.md": true, "loose/Loose notes/idea.md": true,
		"loose/page.html": false, "loose/.obsidian/a.md": false, "loose/../a.md": false, "loose": false,
	} {
		if notes.Writable(path) != want {
			t.Errorf("Writable(%q) = %v", path, !want)
		}
	}
}

func TestAProjectsFolderHoldsNoLooseNotes(t *testing.T) {
	has := func(names ...string) func(string) bool {
		return func(name string) bool { return slices.Contains(names, name) }
	}
	for _, c := range []struct {
		dir  string
		has  []string
		want bool
	}{
		{"Ideas", nil, true},
		{"app", []string{"project.md"}, false},
		{"app", []string{"specs"}, false},
		{"app", []string{".backlog"}, false},
		{"app", []string{"memory"}, false},
		{"Loose notes", []string{"research"}, true},
		{"Ideas/research", []string{"specs"}, true},
		{".obsidian", nil, false},
		{"Ideas/node_modules", nil, false},
	} {
		if notes.Searched(c.dir, has(c.has...)) != c.want {
			t.Errorf("Searched(%q, %v) = %v", c.dir, c.has, !c.want)
		}
	}
}
