package domain_test

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	projects "github.com/apourman/qbs/core/projects/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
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
		machine.Rooted("/home/me/notes"): true, machine.Rooted("/repos/notes"): true, "": false, "notes": false, "../notes": false, "~someone/notes": false,
		machine.Rooted("/repos"): false, machine.Rooted("/x/../repos/"): false, machine.Rooted("/a\nb"): false,
	} {
		if got := projects.NotesRefusal(path, machine.Rooted("/repos")); (got == "") != ok {
			t.Errorf("%q: refusal %q, want ok=%v", path, got, ok)
		}
	}
}

// A whole path starts differently on Windows, and the refusal says how.
func TestNotesRefusalNamesAWholePathOfThisSystem(t *testing.T) {
	want := "starting with ~ or /."
	if runtime.GOOS == "windows" {
		want = `starting with ~ or a drive, such as C:\.`
	}
	if got := projects.NotesRefusal("notes", machine.Rooted("/repos")); !strings.HasSuffix(got, want) {
		t.Errorf("refusal %q, want it to end %q", got, want)
	}
}

func TestMovingTheNotesRemembersWhereTheyWere(t *testing.T) {
	s := projects.Settings{Code: projects.OnServer, Notes: machine.Rooted("/a"), NoGitHub: true}
	for _, c := range []struct {
		to      string
		earlier []string
	}{
		{machine.Rooted("/a"), nil},
		{machine.Rooted("/b"), []string{machine.Rooted("/a")}},
		{machine.Rooted("/c"), []string{machine.Rooted("/a"), machine.Rooted("/b")}},
		{machine.Rooted("/a"), []string{machine.Rooted("/b"), machine.Rooted("/c")}}, // never the current one
		{machine.Rooted("/c"), []string{machine.Rooted("/b"), machine.Rooted("/a")}}, // and each only once
	} {
		s = s.WithNotes(c.to)
		if s.Notes != c.to || !slices.Equal(s.EarlierNotes, c.earlier) || s.Code != projects.OnServer || !s.NoGitHub {
			t.Errorf("to %s: %+v", c.to, s)
		}
	}
	// A folder written by hand with a slash at the end is the same folder.
	got := projects.Settings{Notes: machine.Rooted("/a/"), EarlierNotes: []string{machine.Rooted("/b/"), machine.Rooted("/b")}}.WithNotes(machine.Rooted("/a"))
	if got.Notes != machine.Rooted("/a") || !slices.Equal(got.EarlierNotes, []string{machine.Rooted("/b")}) {
		t.Errorf("by hand: %+v", got)
	}
}

// Whoever chose something before there was a first start is not led through one.
func TestTheFirstStartIsForWhoIsNew(t *testing.T) {
	for want, s := range map[projects.FirstStart]projects.Settings{
		"":             {},
		projects.Begun: {FirstStart: projects.Begun, Code: projects.WithQbs},
		projects.Over:  {Code: projects.OnGitHub},
	} {
		if got := s.Started(); got != want {
			t.Errorf("%+v: %q, want %q", s, got, want)
		}
	}
}
