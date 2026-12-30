package usecases_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestNotesGoOnlyWhereTheUserLetsThem(t *testing.T) {
	d := newDesk()
	if err := d.save(); err != nil {
		t.Fatal(err)
	}
	// A Forgejo on this computer needs no word, and has all of them.
	same(t, "Forgejo here", d.forgejo.sent(), "me/qbs-notes shop-01 s1 after , me/qbs-notes client-01 c1 after , me/qbs-notes unasked-01 u1 after , me/qbs-notes loose-01 l1 after ")
	same(t, "GitHub before it is turned on", d.github.sent()+strings.Join(d.github.made, ""), "")

	if refusal := d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: "my-notes", Online: map[string]bool{"shop": true, "": false}}); refusal != "" {
		t.Fatal(refusal)
	}
	same(t, "GitHub when it is turned on", d.github.sent(), "")
	_ = d.save()
	same(t, "GitHub", d.github.sent(), "me/my-notes shop-01 s1 after ")
	same(t, "Forgejo without anything new", d.forgejo.sent(), "")
	d.shop.commit = "s2"
	_ = d.save()
	same(t, "GitHub then", d.github.sent(), "me/my-notes shop-01 s2 after s1")
	_ = d.save()
	same(t, "GitHub without anything new", d.github.sent(), "")

	if refusal, err := app.NewChooseOnlineUseCase(d.copies()).Execute(app.ChooseOnlineInput{Project: "unasked", Online: true}); refusal != "" || err != nil {
		t.Fatal(refusal, err)
	}
	_ = d.save()
	same(t, "once the user said yes", d.github.sent(), "me/my-notes unasked-01 u1 after ")
	if _, err := app.NewTurnOffSavingUseCase(d.targets).Execute(notes.OnGitHub); err != nil {
		t.Fatal(err)
	}
	d.shop.commit = "s3"
	_ = d.save()
	same(t, "GitHub when it is off", d.github.sent(), "")
}

func TestAForgejoElsewhereIsAskedAboutLikeGitHub(t *testing.T) {
	d := newDesk()
	d.forgejo.here, d.forgejo.address = false, "https://code.example.com"
	_ = d.save()
	same(t, "a Forgejo elsewhere", d.forgejo.sent()+strings.Join(d.forgejo.made, ""), "")
	if refusal := d.turnOn(t, app.TurnOnSavingInput{Place: notes.InForgejo, Repository: notes.SavedNotes}); refusal != "" {
		t.Fatal(refusal)
	}
	_ = d.save()
	same(t, "once turned on", d.forgejo.sent(), "me/qbs-notes shop-01 s1 after , me/qbs-notes loose-01 l1 after ")
	// Another one gets nothing by the word that was given for this one.
	d.forgejo.address = "https://other.example.com"
	d.shop.commit = "s2"
	_ = d.save()
	same(t, "another Forgejo", d.forgejo.sent(), "")
	if shown := d.show(t); shown.Places[0].On || shown.Places[0].Repository != "" {
		t.Errorf("it shows %+v", shown.Places[0])
	}
}

func TestWhatFailsIsShownAndStopsNothingElse(t *testing.T) {
	d := newDesk()
	d.unasked.choice = notes.Online
	d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: notes.SavedNotes})
	d.shop.fails = errors.New("no disk")
	if err := d.save(); err == nil {
		t.Error("it says nothing of the disk")
	}
	same(t, "the others", d.github.sent(), "me/qbs-notes unasked-01 u1 after , me/qbs-notes loose-01 l1 after ")
	d.shop.fails = nil
	_ = d.save()
	d.github.sent()

	// Nothing more is tried once the repository is not private.
	d.github.fails = map[string]error{"": shared.NotSent{Why: shared.NotPrivate, Says: "Everybody can see it."}}
	d.shop.commit, d.loose.commit, d.unasked.commit = "s2", "l2", "u2"
	_ = d.save()
	same(t, "to one that is not private", d.github.sent(), "me/qbs-notes shop-01 s2 after s1")
	at := d.show(t).Places[1]
	if at.Problem != "Everybody can see it." || !at.Attention || !at.On || at.Saved.IsZero() || at.CanBeginAgain() {
		t.Errorf("it shows %+v", at)
	}
	if at := d.show(t).Places[0]; at.Problem != "" {
		t.Errorf("Forgejo shows %+v", at)
	}

	// Without an answer the user hears of it after ten minutes.
	d.github.fails = map[string]error{"": shared.NotSent{Why: shared.NoAnswer, Says: "GitHub does not answer."}}
	d.targets[notes.OnGitHub] = d.targets[notes.OnGitHub].Works()
	_ = d.save()
	if at := d.show(t).Places[1]; at.Attention || at.Problem == "" {
		t.Errorf("at once: %+v", at)
	}
	long := d.targets[notes.OnGitHub]
	long.Since = time.Now().Add(-11 * time.Minute)
	d.targets[notes.OnGitHub] = long
	_ = d.save()
	if at := d.show(t).Places[1]; !at.Attention {
		t.Errorf("after ten minutes: %+v", at)
	}
	d.github.fails = nil
	if err := d.save(); err != nil || d.targets[notes.OnGitHub].Problem != "" {
		t.Error(err, d.targets[notes.OnGitHub])
	}

	// The user disconnects GitHub, and still wants it.
	d.github.address = ""
	_ = d.save()
	if at := d.show(t).Places[1]; !at.Attention || !strings.Contains(at.Problem, "not connected") {
		t.Errorf("without GitHub: %+v", at)
	}

	// Choices that cannot be read let nothing out.
	d.github.address, d.shop.commit, d.shop.unknown = "https://github.com", "s3", errors.New("cannot be read")
	d.github.sent()
	_ = d.save()
	same(t, "with unknown choices", d.github.sent(), "")
}

func TestAChangeOfMindCountsWhileNotesAreSent(t *testing.T) {
	for what, change := range map[string]func(*desk){
		"kept here":  func(d *desk) { d.loose.choice = notes.OnlyHere },
		"turned off": func(d *desk) { _, _ = app.NewTurnOffSavingUseCase(d.targets).Execute(notes.OnGitHub) },
	} {
		d := newDesk()
		d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: notes.SavedNotes})
		d.github.meanwhile = func() { change(d) } // while the shop's notes are sent
		_ = d.save()
		same(t, what, d.github.sent(), "me/qbs-notes shop-01 s1 after ")
	}
}

func TestWhatArrivedCountsAlsoWhenQbsDidNotHearOfIt(t *testing.T) {
	d := newDesk()
	d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: notes.SavedNotes, Online: map[string]bool{"": false}})
	d.github.fails = map[string]error{"shop-01": shared.NotSent{Why: shared.NoAnswer, Says: "No answer."}}
	_ = d.save()
	if sent := d.shop.sent[notes.OnGitHub]; sent.Commit != "" || sent.Trying.Commit != "s1" {
		t.Errorf("without an answer: %+v", sent)
	}
	d.github.tips, d.github.fails, d.shop.commit = map[string]string{"shop-01": "s1"}, nil, "s2"
	d.github.sent()
	_ = d.save()
	same(t, "after the one that arrived", d.github.sent(), "me/qbs-notes shop-01 s2 after s1")
	d.github.fails = map[string]error{"shop-01": shared.NotSent{Why: shared.NoAnswer, Says: "No answer."}}
	d.shop.commit = "s3"
	_ = d.save()
	d.github.fails, d.shop.commit = nil, "s4"
	d.github.sent()
	_ = d.save()
	same(t, "after one that did not", d.github.sent(), "me/qbs-notes shop-01 s4 after s2")
}

func TestASaveThatIsCutOffIsNoFailure(t *testing.T) {
	d := newDesk()
	d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: notes.SavedNotes})
	ctx, stop := context.WithCancel(t.Context())
	d.github.meanwhile = stop // qbs is told to stop while the shop's notes are sent
	d.github.fails = map[string]error{"shop-01": errors.New("signal: killed")}
	if err := app.NewSaveNotesUseCase(d.copies(), d.servers(), d.targets, &d.saving).Execute(ctx); err != nil {
		t.Error(err)
	}
	same(t, "what was begun", d.github.sent(), "me/qbs-notes shop-01 s1 after ")
	if at := d.targets[notes.OnGitHub]; at.Problem != "" {
		t.Errorf("it says %q", at.Problem)
	}
	d.github.meanwhile, d.github.fails, d.github.tips = nil, nil, map[string]string{"shop-01": "s1"}
	_ = d.save()
	same(t, "the rest", d.github.sent(), "me/qbs-notes loose-01 l1 after ")
	if sent := d.shop.sent[notes.OnGitHub]; sent.Commit != "s1" {
		t.Errorf("what had arrived is %+v", sent)
	}
}

func TestNothingIsBegunForAnotherPlaceOnceASaveIsCutOff(t *testing.T) {
	d := newDesk()
	d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: notes.SavedNotes})
	ctx, stop := context.WithCancel(t.Context())
	d.forgejo.meanwhile = stop // while the shop's notes go to Forgejo, which comes first
	if err := app.NewSaveNotesUseCase(d.copies(), d.servers(), d.targets, &d.saving).Execute(ctx); err != nil {
		t.Error(err)
	}
	same(t, "GitHub", d.github.sent(), "")
	if len(d.shop.arrived) != 1 {
		t.Errorf("a copy was made %d times", len(d.shop.arrived))
	}
}
