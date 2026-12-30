package usecases_test

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// notesCopy is what may leave this computer of a project's notes, in memory.
type notesCopy struct {
	project, commit string
	choice          notes.Choice
	fails, unknown  error
	left            []notes.LeftOut
	sent            map[notes.SavingPlace]notes.Sent
	built           int
}

func (c *notesCopy) Project() string                               { return c.project }
func (c *notesCopy) Folder() string                                { return "/notes/" + c.project }
func (c *notesCopy) Dir() string                                   { return "/versions/" + cmp.Or(c.project, "loose") + "-01.git" }
func (c *notesCopy) Choice() (notes.Choice, error)                 { return c.choice, c.unknown }
func (c *notesCopy) Choose(choice notes.Choice) error              { c.choice = choice; return nil }
func (c *notesCopy) Build() (string, error)                        { c.built++; return c.commit, c.fails }
func (c *notesCopy) LeftOut() ([]notes.LeftOut, bool)              { return c.left, true }
func (c *notesCopy) Large() []notes.Large                          { return nil }
func (c *notesCopy) Sent(at notes.SavingPlace) (notes.Sent, error) { return c.sent[at], nil }
func (c *notesCopy) Settle(path, id string, save bool) error {
	if id != "now" {
		return notes.ErrChanged
	}
	c.left = nil
	return nil
}

func (c *notesCopy) Remember(at notes.SavingPlace, sent notes.Sent) error {
	if c.sent == nil {
		c.sent = map[notes.SavingPlace]notes.Sent{}
	}
	c.sent[at] = sent
	return nil
}

type notesCopies []*notesCopy

func (c notesCopies) Copies() ([]notes.Copy, error) {
	var all []notes.Copy
	for _, one := range c {
		all = append(all, one)
	}
	return all, nil
}

// server says what it was sent, as "repository branch commit after last".
type server struct {
	address string
	here    bool
	fails   map[string]error // by branch, or "" for each
	made    []string
	got     []string
	// meanwhile is what the user does while something is sent.
	meanwhile func()
	account   string
}

func (s *server) Where() (string, bool, error) { return s.address, s.here, nil }

func (s *server) Make(name string) (string, bool, error) {
	if err := s.fails["make"]; err != nil {
		return "", false, err
	}
	there := slices.Contains(s.made, name)
	if !there {
		s.made = append(s.made, name)
	}
	return cmp.Or(s.account, "me") + "/" + name, !there, nil
}

func (s *server) Send(repository string, p shared.Parcel) error {
	s.got = append(s.got, strings.Join([]string{repository, p.Branch, p.Commit, "after", p.Last}, " "))
	if s.meanwhile != nil {
		s.meanwhile()
	}
	return errors.Join(s.fails[""], s.fails[p.Branch])
}

func (s *server) sent() string {
	got := strings.Join(s.got, ", ")
	s.got = nil
	return got
}

type targets map[notes.SavingPlace]notes.Target

func (t targets) Targets() (map[notes.SavingPlace]notes.Target, error) { return maps.Clone(t), nil }
func (t targets) Change(at notes.SavingPlace, change func(notes.Target) notes.Target) error {
	t[at] = change(t[at])
	return nil
}

// desk is a computer with the notes of a shop, of a client, and of a project nobody was asked
// about, with a Forgejo of its own, and GitHub.
type desk struct {
	shop, client, unasked, loose *notesCopy
	forgejo, github              *server
	targets                      targets
	saving                       sync.Mutex
}

func newDesk() *desk {
	return &desk{
		shop: &notesCopy{project: "shop", commit: "s1", choice: notes.Online}, client: &notesCopy{project: "client", commit: "c1", choice: notes.OnlyHere},
		unasked: &notesCopy{project: "unasked", commit: "u1"}, loose: &notesCopy{commit: "l1", choice: notes.Online},
		forgejo: &server{address: "http://127.0.0.1:4000", here: true}, github: &server{address: "https://github.com"}, targets: targets{},
	}
}

func (d *desk) copies() notesCopies { return notesCopies{d.shop, d.client, d.unasked, d.loose} }

func (d *desk) servers() map[notes.SavingPlace]notes.Server {
	return map[notes.SavingPlace]notes.Server{notes.InForgejo: d.forgejo, notes.OnGitHub: d.github}
}

func (d *desk) save() error {
	return app.NewSaveNotesUseCase(d.copies(), d.servers(), d.targets, &d.saving).Execute()
}

func (d *desk) turnOn(t *testing.T, in app.TurnOnSavingInput) notes.Refusal {
	t.Helper()
	refusal, err := app.NewTurnOnSavingUseCase(d.copies(), d.servers(), d.targets).Execute(in)
	if err != nil {
		t.Fatal(err)
	}
	return refusal
}

func (d *desk) show(t *testing.T) app.ShownSaving {
	t.Helper()
	shown, err := app.NewShowSavingUseCase(d.copies(), d.servers(), d.targets).Execute()
	if err != nil {
		t.Fatal(err)
	}
	return shown
}

func same(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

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

func TestTurningOnSavingIsRefusedInWords(t *testing.T) {
	d := newDesk()
	for want, in := range map[notes.Refusal]app.TurnOnSavingInput{
		notes.NoSuchPlace:  {Place: "elsewhere", Repository: "x"},
		notes.NoRepository: {Place: notes.OnGitHub, Repository: "../x"},
	} {
		if got := d.turnOn(t, in); got != want {
			t.Errorf("%+v: %q", in, got)
		}
	}
	d.github.fails = map[string]error{"make": errors.New("It is not private.")}
	if got := d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: "x"}); got != "It is not private." || d.targets[notes.OnGitHub].Repository != "" {
		t.Errorf("%q, %+v", got, d.targets)
	}
	d.github.address = ""
	if got := d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: "x"}); got != notes.NotConnected {
		t.Errorf("without GitHub: %q", got)
	}
}

func TestAFileIsSettledOnlyAsTheUserSawIt(t *testing.T) {
	d := newDesk()
	d.shop.left = []notes.LeftOut{{Path: at, ID: "now"}}
	settle := app.NewSettleLeftOutUseCase(d.copies())
	if refusal, err := settle.Execute(app.SettleLeftOutInput{Project: "shop", Path: at, ID: "before", Save: true}); refusal != notes.OtherNow || err != nil {
		t.Error(refusal, err)
	}
	if refusal, err := settle.Execute(app.SettleLeftOutInput{Project: "shop", Path: at, ID: "now", Save: true}); refusal != "" || err != nil || d.shop.built == 0 {
		t.Error(refusal, err, d.shop.built)
	}
	if refusal, _ := settle.Execute(app.SettleLeftOutInput{Project: "none", Path: at, ID: "now"}); refusal != notes.NoSuchCopy {
		t.Error(refusal)
	}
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
