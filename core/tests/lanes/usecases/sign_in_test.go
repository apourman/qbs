package usecases_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

// accounts are what is kept of each agent, and doorway the sandbox to sign in with it.
type (
	accounts struct {
		lanes.Lanes
		kept lanes.Account
	}
	doorway struct {
		lanes.Rooms
		did []string
	}
	signsIn struct {
		lanes.Agent
		doorway  *doorway
		signedIn bool
		err      error
	}
	// takesConsole can be signed in to with a Console account too.
	takesConsole struct{ signsIn }
)

func (a *accounts) Account(string) (lanes.Account, error) { return a.kept, nil }
func (a *accounts) UpdateAccount(_ string, change func(*lanes.Account)) error {
	change(&a.kept)
	return nil
}
func (d *doorway) Remove(context.Context, string) error {
	d.did = append(d.did, "remove")
	return nil
}
func (d *doorway) Open(context.Context, lanes.Project, string, string) (lanes.Given, error) {
	d.did = append(d.did, "open")
	return lanes.Given{}, nil
}
func (d *doorway) OpenToSignIn(context.Context, string, string) error {
	d.did = append(d.did, "open")
	return nil
}
func (signsIn) Name() string { return "Claude" }
func (s signsIn) SignIn(context.Context, string, lanes.Terminal) error {
	s.doorway.did = append(s.doorway.did, "terminal")
	return s.err
}
func (s signsIn) SignInByLink(_ context.Context, _ string, show func(string)) error {
	show("https://claude.example")
	return s.err
}
func (s signsIn) SignedIn(context.Context, string) (bool, error) { return s.signedIn, nil }

func TestSigningInIsRememberedOnlyWhenItWorked(t *testing.T) {
	broke := errors.New("it broke")
	for name, c := range map[string]struct {
		signedIn, byLink bool
		err              error
		did              string
	}{
		"by a link":            {true, true, nil, "remove open https://claude.example remove"},
		"on a terminal":        {true, false, nil, "remove open terminal remove"},
		"not signed in":        {false, true, nil, "remove open https://claude.example remove"},
		"a command that fails": {true, true, broke, "remove open https://claude.example remove"},
	} {
		kept, room := &accounts{}, &doorway{}
		agent, in := signsIn{doorway: room, signedIn: c.signedIn, err: c.err}, usecases.SignInToAgentInput{}
		if c.byLink {
			in.ShowLink = func(link string) { room.did = append(room.did, link) }
		}
		signedIn, err := usecases.NewSignInToAgentUseCase(kept, room, agent).Execute(t.Context(), in)
		if worked := c.signedIn && c.err == nil; signedIn != worked || !errors.Is(err, c.err) || kept.kept.SignedIn.IsZero() == worked {
			t.Errorf("%s: %v, %v, kept %+v", name, signedIn, err, kept.kept)
		}
		if did := strings.Join(room.did, " "); did != c.did {
			t.Errorf("%s: it did %q", name, did)
		}
		// One that ends the earlier sign-in and is then given up leaves nobody signed in.
		kept.kept.SignedIn = time.Now()
		if _, _ = usecases.NewSignInToAgentUseCase(kept, room, agent).Execute(t.Context(), in); kept.kept.SignedIn.IsZero() == c.signedIn {
			t.Errorf("%s: with an earlier sign-in, kept %+v", name, kept.kept)
		}
	}
}

func (s takesConsole) SignInToConsole(context.Context, string, lanes.Terminal) error {
	s.doorway.did = append(s.doorway.did, "console")
	return s.err
}

func TestAConsoleAccountSignsInOnATerminal(t *testing.T) {
	kept, room := &accounts{}, &doorway{}
	agent := takesConsole{signsIn{doorway: room, signedIn: true}}
	signedIn, err := usecases.NewSignInToAgentUseCase(kept, room, agent).Execute(t.Context(), usecases.SignInToAgentInput{Console: true})
	if did := strings.Join(room.did, " "); !signedIn || err != nil || kept.kept.SignedIn.IsZero() || did != "remove open console remove" {
		t.Errorf("%v, %v, kept %+v, it did %q", signedIn, err, kept.kept, did)
	}
	// An agent without one says so, and nothing is made for it.
	room.did = nil
	_, err = usecases.NewSignInToAgentUseCase(kept, room, agent.signsIn).Execute(t.Context(), usecases.SignInToAgentInput{Console: true})
	if err == nil || len(room.did) != 0 {
		t.Errorf("%v, it did %v", err, room.did)
	}
}
