package domain_test

import (
	"slices"
	"testing"

	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestNamesThatWindowsCannotHave(t *testing.T) {
	names := []string{"src/a.ts", "a:b.txt", "docs/what?.md", "nul", "src/con.txt", "console.txt", "ends./x", "README", "readme", "tab\there", "ünï — 日本.md", ".env"}
	want := []string{"a:b.txt", "docs/what?.md", "nul", "src/con.txt", "ends./x", "README and readme", "tab\there"}
	if got := shared.Unfit(names); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
