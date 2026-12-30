package domain_test

import (
	"maps"
	"strings"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
)

func TestTwoSpellingsOfOneFileAreOneNote(t *testing.T) {
	from := map[string]notes.File{"specs/A.md": {}, "specs/b.md": {}, "specs/c.md": {}, "specs/C.md": {}, "specs/d.md": {}}
	m := map[string]int{"specs/a.md": 1, "specs/b.md": 2, "Specs/C.md": 3, "specs/c.md": 4, "specs/D.md": 5, "specs/e.md": 6}
	// A disk that tells no capitals apart, but for d.md, which is two files there.
	notes.Respell(from, m, func(path, as string) bool { return strings.EqualFold(path, as) && as != "specs/d.md" })
	want := map[string]int{"specs/A.md": 1, "specs/b.md": 2, "specs/C.md": 3, "specs/c.md": 4, "specs/D.md": 5, "specs/e.md": 6}
	if !maps.Equal(m, want) {
		t.Errorf("respelled: %v, want %v", m, want)
	}
}

func TestWhatIsSaidAfterSomethingWasCopied(t *testing.T) {
	why := notes.LeadsOut("x/out").Late().Error()
	if strings.Contains(why, "Nothing was changed") || !strings.Contains(why, "Nothing was switched or deleted.") || !strings.Contains(why, "x/out") {
		t.Errorf("it says %q", why)
	}
}
