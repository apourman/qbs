package usecases_test

import (
	"strings"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestSavingBeginsAgainWhereSomebodyDeletedOrChangedIt(t *testing.T) {
	d := newDesk()
	d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: notes.SavedNotes})
	_ = d.save()
	d.github.sent()
	again := func() {
		t.Helper()
		if !d.show(t).Places[1].CanBeginAgain() {
			t.Error("it does not offer to begin again")
		}
		d.github.fails, d.github.got = nil, nil
		if refusal, err := app.NewBeginSavingAgainUseCase(d.copies(), d.servers(), d.targets, &d.saving).Execute(notes.OnGitHub); refusal != "" || err != nil {
			t.Fatal(refusal, err)
		}
		_ = d.save()
	}
	d.github.fails = map[string]error{"shop-01": shared.NotSent{Why: shared.BranchChanged, Says: "Changed."}}
	d.shop.commit, d.loose.commit = "s2", "l2"
	_ = d.save()
	same(t, "the others go on", d.github.sent(), "me/qbs-notes shop-01 s2 after s1, me/qbs-notes loose-01 l2 after l1")
	again()
	same(t, "a changed branch stays", d.github.sent(), "me/qbs-notes shop-01--2 s2 after ")

	d.github.fails = map[string]error{"shop-01--2": shared.NotSent{Why: shared.BranchGone, Says: "Deleted."}}
	d.shop.commit = "s3"
	_ = d.save()
	again()
	same(t, "a deleted branch", d.github.sent(), "me/qbs-notes shop-01--2 s3 after ")

	d.github.fails, d.github.made = map[string]error{"": shared.NotSent{Why: shared.RepositoryGone, Says: "Gone."}}, nil
	d.shop.commit = "s4"
	_ = d.save()
	d.github.account = "somebody-else"
	if refusal, err := app.NewBeginSavingAgainUseCase(d.copies(), d.servers(), d.targets, &d.saving).Execute(notes.OnGitHub); refusal != notes.OtherAccount || err != nil {
		t.Errorf("with another account: %q %v", refusal, err)
	}
	d.github.account, d.github.made = "", nil
	same(t, "nothing makes it by itself", strings.Join(d.github.made, ""), "")
	again()
	same(t, "a deleted repository", d.github.sent(), "me/qbs-notes shop-01--2 s4 after , me/qbs-notes loose-01 l2 after ")
}
