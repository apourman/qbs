package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNewNote(t *testing.T) {
	for _, c := range []struct {
		path, content     string
		title, area, text string
		kind              Kind
	}{
		{"specs/auth/spec.md", "# Sign `in`\n\nBody", "Sign in", "auth", "Body", Spec},
		{"specs/auth/spec.md", "## Problem\n\nBody", "auth spec", "auth", "## Problem\n\nBody", Spec},
		{"specs/auth/tickets/01-x.md", "", "01-x.md", "auth", "", Ticket},
		{"research/a.md", "---\ntitle: \"From fields\"\n---\n\n# Heading\nBody", "From fields", "", "Body", Research},
		{"artifacts/ui/mock.html", "<html><title>Mock &amp;\n up</title>", "Mock & up", "ui", "", Page},
		{"artifacts/ui/mock.html", "<html>", "mock.html", "ui", "", Page},
		{"memory/a-slug.md", "---\nname: a-slug\ndescription: \"What it says\"\n---\n\nBody", "What it says", "", "Body", Remembered},
	} {
		n := NewNote("p", c.path, time.Time{}, c.content)
		if n.Title != c.title || n.Area != c.area || n.Text != c.text || n.Kind != c.kind {
			t.Errorf("%s = %q %q %q %q, want %q %q %q %q", c.path, n.Title, n.Area, n.Text, n.Kind, c.title, c.area, c.text, c.kind)
		}
	}
}

func TestIsNote(t *testing.T) {
	for path, want := range map[string]bool{
		"specs/a/spec.md": true, "artifacts/a/b.html": true, "artifacts/index.md": false,
		"research/a/page.html": false, "backlog/items/001-a.md": false, "memory/a.md": true, "memory/MEMORY.md": false, "specs/a/pic.png": false,
	} {
		if IsNote(path) != want {
			t.Errorf("IsNote(%q) = %v", path, !want)
		}
	}
}

func TestMatch(t *testing.T) {
	long := strings.Repeat("é", 100) + " the Horse jumps " + strings.Repeat("é", 100)
	for _, c := range []struct {
		query, title, about, text string
		snippet                   string
		inTitle, ok               bool
	}{
		{"horse idle", "The horse's IDLE", "", "", "", true, true},
		{"horse ispar", "The horse", "Ispar", "a horse", "a horse", false, true},
		{"horse cow", "The horse", "", "", "", false, false},
		{"  ", "The horse", "", "", "", false, false},
		{"horse", "x", "", long, "…" + strings.Repeat("é", 38) + " the Horse jumps " + strings.Repeat("é", 37) + "…", false, true},
	} {
		snippet, inTitle, ok := Match(c.query, c.title, c.about, c.text)
		if snippet != c.snippet || inTitle != c.inTitle || ok != c.ok {
			t.Errorf("Match(%q, %q) = %q %v %v, want %q %v %v", c.query, c.title, snippet, inTitle, ok, c.snippet, c.inTitle, c.ok)
		}
	}
}

func TestExcerptIsTheFirstPlainParagraph(t *testing.T) {
	for text, want := range map[string]string{
		"## What\n\n> quote\n\nThe **first**\nparagraph.\n\nNext":  "The first paragraph.",
		"## What\nRight below [the spec](../a.md).\n![pic](b.png)": "Right below the spec.",
		"- only\n- a list": "",
		"<div align=\"center\">\n\n# QBS\n\n### Calm\n\nPrepares\na repository.\n\n<p>": "Prepares a repository.",
	} {
		if got := Excerpt(text); got != want {
			t.Errorf("Excerpt(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestCopyHostIsNeverThisComputer(t *testing.T) {
	for remote, want := range map[string]string{
		"https://user:secret@github.com/me/x.git": "github.com",
		"git@github.com:me/x.git":                 "github.com",
		"ssh://git@localhost:2222/me/x.git":       "",
		"http://127.0.0.1:3000/me/x.git":          "",
		"http://[::1]:3000/me/x.git":              "",
		"ssh://git@192.168.1.5/me/x.git":          "192.168.1.5",
		"file:///srv/x.git":                       "",
		"/mnt/d/x.git":                            "",
		"../x.git":                                "",
		`C:\x.git`:                                "",
	} {
		p := Profile{Git: true, Remotes: []string{"ssh://git@localhost/me/x.git", remote}}
		if p.CopyHost() != want || p.OnlyHere() != (want == "") {
			t.Errorf("%s: CopyHost = %q, OnlyHere = %v; want %q", remote, p.CopyHost(), p.OnlyHere(), want)
		}
	}
	if (Profile{}).OnlyHere() {
		t.Error("a project that is no repository has no code to lose")
	}
}

func TestExcerptOfALongParagraphEndsAtASentence(t *testing.T) {
	if got := Excerpt("One. Two. " + strings.Repeat("long ", 50)); got != "One. Two." {
		t.Errorf("Excerpt = %q", got)
	}
}

func TestPlacesLeadToEachRepositoryWithoutItsPassword(t *testing.T) {
	p := Profile{Forge: "http://localhost:3000/", Remotes: []string{
		"ssh://git@localhost:2222/me/x.git", "https://me:secret@github.com/me/x.git", "git@github.com:me/x.git",
		"https://me:secret@example.com/git/x.git", "git@example.com:me/x.git", "/srv/x.git",
	}}
	want := []Place{
		{"Forgejo", "me/x", "http://localhost:3000/me/x"}, {"GitHub", "me/x", "https://github.com/me/x"},
		{"example.com", "git/x", "https://example.com/git/x"}, {"example.com", "me/x", ""}, {"This computer", "srv/x", ""},
	}
	if got := p.Places(); !slices.Equal(got, want) {
		t.Errorf("Places = %+v\nwant     %+v", got, want)
	}
	p.Forge = "javascript:alert(1)"
	if got := p.Places()[0]; got != (Place{"This computer", "me/x", ""}) {
		t.Errorf("a Forge that is no web address gave %+v", got)
	}
}

func TestNeedsYou(t *testing.T) {
	for status, want := range map[string]bool{"open": false, "doing": false, "done": false, "dropped": false, "triage": true, "": true} {
		if (Item{Status: status}).NeedsYou() != want {
			t.Errorf("status %q: NeedsYou = %v", status, !want)
		}
	}
}
