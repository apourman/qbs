package usecases_test

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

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
	arrived         []notes.Sent
}

func (c *notesCopy) Project() string                  { return c.project }
func (c *notesCopy) FolderOf(string) string           { return "/notes/" + c.project }
func (c *notesCopy) Hold() func()                     { return func() {} }
func (c *notesCopy) Dir() string                      { return "/versions/" + cmp.Or(c.project, "loose") + "-01.git" }
func (c *notesCopy) Choice() (notes.Choice, error)    { return c.choice, c.unknown }
func (c *notesCopy) Choose(choice notes.Choice) error { c.choice = choice; return nil }

// Build makes nothing new after what it made already.
func (c *notesCopy) Build(_ notes.SavingPlace, arrived notes.Sent) (notes.Made, error) {
	c.arrived = append(c.arrived, arrived)
	return notes.Made{Commit: c.commit, Of: "of " + c.commit}, c.fails
}
func (c *notesCopy) LeftOut() []notes.LeftOut                      { return c.left }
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
	// tips has the latest commit of each branch.
	tips map[string]string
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

func (s *server) Send(_ context.Context, repository string, p shared.Parcel) error {
	s.got = append(s.got, strings.Join([]string{repository, p.Branch, p.Commit, "after", p.Last}, " "))
	if s.meanwhile != nil {
		s.meanwhile()
	}
	if err := errors.Join(s.fails[""], s.fails[p.Branch]); err != nil {
		return err
	}
	if s.tips == nil {
		s.tips = map[string]string{}
	}
	s.tips[p.Branch] = p.Commit
	return nil
}

func (s *server) Tip(_ context.Context, _ string, p shared.Parcel) (string, error) {
	return s.tips[p.Branch], s.fails[""]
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
	return app.NewSaveNotesUseCase(d.copies(), d.servers(), d.targets, &d.saving).Execute(context.Background())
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
