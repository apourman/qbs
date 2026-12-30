package domain_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
)

func TestNewNoteIsNamedAfterItsTitle(t *testing.T) {
	for _, test := range []struct {
		folder, area, title, path string
		refusal                   notes.Refusal
	}{
		{"research", "", " How  refunds work? ", "research/how-refunds-work.md", ""},
		{"research", "Check out", "Refunds", "research/check-out/refunds.md", ""},
		{"specs", "", "Sign in", "specs/sign-in/spec.md", ""},
		{"specs", "auth", "Sign in", "specs/auth/spec.md", ""},
		{"research", "", "Größe 日本", "research/größe-日本.md", ""},
		{"research", "../..", "../../x", "research/x.md", ""},
		{"research", "", " ", "", notes.NoTitle},
		{"research", "", "?!", "", notes.BadName},
		{"research", "", "Con", "", notes.BadName},
		{"research", "bin", "Unseen", "", notes.BadName}, // the pages look in no such folder
		{"backlog", "", "Item", "", notes.NoKind},
	} {
		path, _, refusal := notes.New(test.folder, test.area, test.title)
		if path != test.path || refusal != test.refusal {
			t.Errorf("%q in %q: %q, %q", test.title, test.area, path, refusal)
		}
	}
}

func TestRenamedStaysInItsFolderAndWorksOnWindows(t *testing.T) {
	for name, want := range map[string]string{
		"auth/sign in": "research/auth/sign in.md", "plan.md": "research/plan.md",
		"": "", "../specs/x": "", "a/../b": "", "/x": "", "a//b": "", `a\b`: "", "c:x": "", "nul": "", "aux.old/x": "", ".hidden": "", "x.": "", "x /y": "", "a\nb": "",
	} {
		if got, refusal := notes.Renamed("research/x.md", name); got != want || (refusal == "") != (want != "") {
			t.Errorf("%q: %q, %q", name, got, refusal)
		}
	}
	if got, _ := notes.Renamed("artifacts/x.md", "index"); got != "" {
		t.Errorf("a note took the name of the agents' list: %s", got)
	}
}

func TestWritableIsMarkdownInANoteFolder(t *testing.T) {
	for path, want := range map[string]bool{
		"specs/a/spec.md": true, "memory/a.md": true, "artifacts/a.md": true,
		"artifacts/a.html": false, "backlog/items/001.md": false, "project.md": false, "specs/../project.md": false, "memory/MEMORY.md": false, "other/a.md": false,
	} {
		if notes.Writable(path) != want {
			t.Errorf("%s: want %v", path, want)
		}
	}
}

func TestWrittenKeepsHowAFileWasWritten(t *testing.T) {
	for was, want := range map[string]string{"a\nb\n": "a\nc\n", "a\r\nb\r\n": "a\r\nc\r\n", "\ufeffa\r\nb\r\n": "\ufeffa\r\nc\r\n", "": "a\nc\n"} {
		if got := string(notes.Written([]byte(was), "a\nc\n")); got != want {
			t.Errorf("%q became %q, want %q", was, got, want)
		}
		if text, _ := notes.Shown([]byte(was)); string(notes.Written([]byte(was), text)) != was {
			t.Errorf("%q does not stay as it was", was)
		}
	}
	if _, ok := notes.Shown([]byte("\xff")); ok {
		t.Error("what is no text would be spoiled by saving it")
	}
}
