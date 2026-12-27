package domain

import (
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
		"research/a/page.html": false, "backlog/items/001-a.md": false, "specs/a/pic.png": false,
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
	} {
		if got := Excerpt(text); got != want {
			t.Errorf("Excerpt(%q) = %q, want %q", text, got, want)
		}
	}
}
