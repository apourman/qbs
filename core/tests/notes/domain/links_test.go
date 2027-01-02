package domain_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
)

func TestLinksLeadToTheSameNoteInTheNotesFolder(t *testing.T) {
	links := notes.NewLinks(notes.Folders{"backlog": "/code/x/.backlog", "specs": "/code/x/.specs", "research": "/code/x/.research", "artifacts": "/code/x/.artifacts"}, "/code/x")
	for _, test := range []struct{ path, was, is string }{
		{"backlog/items/001-a.md", "[Spec](../../.specs/auth/spec.md#login), [too](.specs/auth/spec.md) and [too](/code/x/.specs/auth/spec.md)", "[Spec](../../specs/auth/spec.md#login), [too](../../specs/auth/spec.md) and [too](../../specs/auth/spec.md)"},
		{"specs/auth/spec.md", "[a](<../../.research/auth/a b.md>) ![p](../../.artifacts/p.png \"P\") [f](../../.backlog/)", "[a](<../../research/auth/a b.md>) ![p](../../artifacts/p.png \"P\") [f](../../backlog/)"},
		{"specs/auth/spec.md", "[self](../../.specs/chat/spec.md) [[.research/a|A]]\n\n[1]: ../../.research/a.md\n", "[self](../chat/spec.md) [[../../research/a|A]]\n\n[1]: ../../research/a.md\n"},
		{"specs/spec.md", "[`.research/a.md`](../.research/a.md)", "[`.research/a.md`](../research/a.md)"},
		{"artifacts/a/page.html", `<a href="../../.research/a.md">a</a><img src='img/a.png'>`, `<a href="../../research/a.md">a</a><img src='img/a.png'>`},
	} {
		if got := string(links.Change(test.path, []byte(test.was))); got != test.is {
			t.Errorf("%s: %s\nbecame   %s\nand not  %s", test.path, test.was, got, test.is)
		}
	}
	for _, same := range []string{
		"[a](other.md) [b](../chat/spec.md) [c](../../src/main.go) [d](https://example.com/.specs/a.md) [e](#there) [f](.specsheet/a.md) [g](/other/.specs/a.md)",
		"`[a](../../.research/a.md)`\n\n```\n[a](.specs/a.md)\n```\n",
		"Written in .specs/auth/spec.md, as `.specs/auth/spec.md` says.",
	} {
		if got := string(links.Change("specs/auth/spec.md", []byte(same))); got != same {
			t.Errorf("%s\nbecame %s", same, got)
		}
	}
	if got := string(links.Back().Change("backlog/items/001-a.md", []byte("[a](../../specs/a.md) [b](002-b.md)"))); got != "[a](../../.specs/a.md) [b](002-b.md)" {
		t.Errorf("on the way back: %s", got)
	}
}
