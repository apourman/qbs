package domain_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
)

func TestBranchesHaveNamesThatGitTakes(t *testing.T) {
	for dir, want := range map[string]string{
		"/x/recipe-box-0123456789ab.git": "recipe-box-0123456789ab",
		"/x/My notes: a..b-01.git":       "My-notes-a-b-01",
		"/x/-odd~name^-01.git":           "odd-name-01",
		"/x/Rezepte für zwei-01.git":     "Rezepte-für-zwei-01",
	} {
		if got := notes.Branch(dir); got != want {
			t.Errorf("%s: %q, want %q", dir, got, want)
		}
	}
	sent := notes.Sent{Branch: "a--b-01"}
	for _, want := range []string{"a--b-01--2", "a--b-01--3"} {
		if sent.Branch = sent.Next(); sent.Branch != want {
			t.Errorf("got %q, want %q", sent.Branch, want)
		}
	}
	for name, fine := range map[string]bool{"qbs-notes": true, "notes_2.0": true, "": false, "a/b": false, "../x": false, "a b": false, "x.git": false, "-x": false} {
		if (notes.RepositoryRefusal(name) == "") != fine {
			t.Errorf("%q: %q", name, notes.RepositoryRefusal(name))
		}
	}
}

func TestANoOnAnyCardIsANo(t *testing.T) {
	for _, c := range []struct {
		cards      []notes.Choice
		remembered notes.Choice
		want       notes.Choice
	}{
		{nil, notes.NotAsked, notes.NotAsked},
		{nil, notes.Online, notes.Online},
		{[]notes.Choice{notes.Online}, notes.OnlyHere, notes.Online},
		{[]notes.Choice{notes.Online, notes.OnlyHere}, notes.Online, notes.OnlyHere},
	} {
		if got := notes.Decide(c.cards, c.remembered); got != c.want {
			t.Errorf("%v, remembered %q: %q", c.cards, c.remembered, got)
		}
	}
	if notes.NotAsked.Leaves(false) || notes.OnlyHere.Leaves(false) || !notes.Online.Leaves(false) || !notes.OnlyHere.Leaves(true) {
		t.Error("notes leave without a yes, or not to a server on this computer")
	}
}
