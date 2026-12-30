package domain_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	projects "github.com/apourman/qbs/core/projects/domain"
)

func TestAuthorRefusal(t *testing.T) {
	for _, c := range []struct {
		author projects.Author
		ok     bool
	}{
		{projects.Author{Name: "Sam Rivers", Email: "sam@example.com"}, true},
		{projects.Author{Name: "山田", Email: "y@localhost"}, true},
		{projects.Author{Name: "--unset", Email: "a@b"}, true},
		{projects.Author{Name: "", Email: "sam@example.com"}, false},
		{projects.Author{Name: "...", Email: "sam@example.com"}, false}, // Git would drop it all
		{projects.Author{Name: "Sam <x>", Email: "sam@example.com"}, false},
		{projects.Author{Name: "Sam\x00", Email: "sam@example.com"}, false},
		{projects.Author{Name: "Sam", Email: ""}, false},
		{projects.Author{Name: "Sam", Email: "sam"}, false},
		{projects.Author{Name: "Sam", Email: "@example.com"}, false},
		{projects.Author{Name: "Sam", Email: "sam@example.com> x"}, false},
	} {
		if got := c.author.Refusal(); (got == "") != c.ok {
			t.Errorf("%+v: refusal %q, want ok=%v", c.author, got, c.ok)
		}
	}
	if got := (projects.Author{Name: " Sam\n  Rivers ", Email: " a@b "}).Tidy(); got != (projects.Author{Name: "Sam Rivers", Email: "a@b"}) {
		t.Errorf("tidy = %+v", got)
	}
}

func TestNotesRefusal(t *testing.T) {
	for path, ok := range map[string]bool{
		rooted("/home/me/notes"): true, rooted("/repos/notes"): true, "": false, "notes": false, "../notes": false, "~someone/notes": false,
		rooted("/repos"): false, rooted("/x/../repos/"): false, rooted("/a\nb"): false,
	} {
		if got := projects.NotesRefusal(path, rooted("/repos")); (got == "") != ok {
			t.Errorf("%q: refusal %q, want ok=%v", path, got, ok)
		}
	}
}

func TestMovingTheNotesRemembersWhereTheyWere(t *testing.T) {
	s := projects.Settings{Code: projects.OnServer, Notes: rooted("/a"), NoGitHub: true}
	for _, c := range []struct {
		to      string
		earlier []string
	}{
		{rooted("/a"), nil},
		{rooted("/b"), []string{rooted("/a")}},
		{rooted("/c"), []string{rooted("/a"), rooted("/b")}},
		{rooted("/a"), []string{rooted("/b"), rooted("/c")}}, // never the current one
		{rooted("/c"), []string{rooted("/b"), rooted("/a")}}, // and each only once
	} {
		s = s.WithNotes(c.to)
		if s.Notes != c.to || !slices.Equal(s.EarlierNotes, c.earlier) || s.Code != projects.OnServer || !s.NoGitHub {
			t.Errorf("to %s: %+v", c.to, s)
		}
	}
	// A folder written by hand with a slash at the end is the same folder.
	got := projects.Settings{Notes: rooted("/a/"), EarlierNotes: []string{rooted("/b/"), rooted("/b")}}.WithNotes(rooted("/a"))
	if got.Notes != rooted("/a") || !slices.Equal(got.EarlierNotes, []string{rooted("/b")}) {
		t.Errorf("by hand: %+v", got)
	}
}

// rooted is path, written with slashes from the root, as a whole path of this system:
// Windows wants a drive before it, and \ between its names.
func rooted(path string) string {
	return filepath.FromSlash(filepath.VolumeName(os.TempDir()) + path)
}
