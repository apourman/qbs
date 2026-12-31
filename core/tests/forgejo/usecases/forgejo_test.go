package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/apourman/qbs/core/forgejo/domain"
	"github.com/apourman/qbs/core/forgejo/usecases"
)

// server is a Forgejo in memory. It fails at the step that fails names.
type server struct {
	domain.Server
	made    bool
	running bool
	fails   string
	did     []string
}

func (s *server) step(name string) error {
	s.did = append(s.did, name)
	if s.fails == name {
		return errors.New("it broke")
	}
	return nil
}

func (s *server) Account() (domain.Account, error) {
	if s.fails == "account" {
		return domain.Account{}, errors.New("it cannot be read")
	}
	if !s.made {
		return domain.Account{}, domain.ErrNone
	}
	return domain.Account{Port: 20001, User: "me", Password: "secret"}, nil
}

func (s *server) Make(context.Context) (domain.Account, error) {
	if err := s.step("make"); err != nil {
		return domain.Account{}, err
	}
	s.made = true
	return s.Account()
}

func (s *server) Start(context.Context) error {
	err := s.step("start")
	s.running = err == nil
	return err
}

func (s *server) Stop(context.Context) error              { s.running = false; return s.step("stop") }
func (s *server) Key(context.Context) (string, error)     { return "key", s.step("key") }
func (s *server) Knows(context.Context) (bool, error)     { return s.fails != "knows", nil }
func (s *server) Answers(context.Context) bool            { return s.running }
func (s *server) Release() (domain.Release, error)        { return domain.Release{Version: "15.0.15"}, nil }
func (s *server) Use(context.Context) (domain.Use, error) { return domain.Use{Disk: 7}, nil }

type connected string

func (c connected) ConnectedAddress() string { return string(c) }

const (
	ours  = "http://127.0.0.1:20001"
	owned = "https://git.example.com"
)

func TestSetUpForgejo(t *testing.T) {
	for name, c := range map[string]struct {
		server  server
		to      connected
		did     []string
		refused bool
		fails   bool
	}{
		"for the first time":              {server{}, "", []string{"make", "start", "key"}, false, false},
		"again, after a user's own":       {server{made: true}, "", []string{"start", "key"}, false, false},
		"again, while it is connected":    {server{made: true}, ours, []string{"start", "key"}, false, false},
		"beside a user's own":             {server{}, owned, nil, true, false},
		"beside a user's own, made once":  {server{made: true}, owned, nil, true, false},
		"when it cannot be made":          {server{fails: "make"}, "", []string{"make"}, false, true},
		"when it does not start":          {server{made: true, fails: "start"}, "", []string{"start"}, false, true},
		"when its account cannot be read": {server{made: true, fails: "account"}, "", nil, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := usecases.NewSetUpForgejoUseCase(&c.server, c.to).Execute(t.Context(), usecases.SetUpForgejoInput{})
			if (err != nil) != c.fails || (out.Refusal != "") != c.refused || !slices.Equal(c.server.did, c.did) {
				t.Errorf("%+v, %v, and it did %v", out, err, c.server.did)
			}
			if done := !c.fails && !c.refused; done != (out.Address == ours && out.Key == "key") {
				t.Errorf("to sign in there is %+v", out)
			}
		})
	}
}

// A new project in it needs it to run, and no new key while qbs has one.
func TestSetUpForgejoKeepsTheSignInItHas(t *testing.T) {
	for name, c := range map[string]struct {
		to  connected
		key string
	}{"signed in": {ours, ""}, "not yet": {"", "key"}} {
		s := server{made: true}
		out, err := usecases.NewSetUpForgejoUseCase(&s, c.to).Execute(t.Context(), usecases.SetUpForgejoInput{KeepSignIn: true})
		if err != nil || out.Key != c.key || !s.running {
			t.Errorf("%s: %+v, %v, and it did %v", name, out, err, s.did)
		}
	}
}

// keys holds the token of the Forgejo that is connected.
type keys struct{}

func (keys) ConnectedKey() (string, error) { return "the key", nil }

// Git gets the key only for the address of the one that comes with qbs, while qbs works with it
// and it runs: any program can answer there while it is off.
func TestGitGetsTheKeyOnlyWhileForgejoRuns(t *testing.T) {
	for name, c := range map[string]struct {
		server server
		to     connected
		host   string
		given  bool
	}{
		"while it runs":     {server{made: true, running: true}, ours, "127.0.0.1:20001", true},
		"as localhost":      {server{made: true, running: true}, ours, "localhost:20001", true},
		"while it is off":   {server{made: true}, ours, "127.0.0.1:20001", false},
		"another port":      {server{made: true, running: true}, ours, "127.0.0.1:20002", false},
		"another computer":  {server{made: true, running: true}, ours, "git.example.com", false},
		"qbs works with no": {server{made: true, running: true}, "", "127.0.0.1:20001", false},
		"a user's own":      {server{made: true, running: true}, owned, "127.0.0.1:20001", false},
		"none was made":     {server{}, ours, "127.0.0.1:20001", false},
	} {
		key, err := usecases.NewReadForgejoKeyUseCase(&c.server, c.to, keys{}).Execute(t.Context(), c.host)
		want := usecases.ForgejoKey{}
		if c.given {
			want = usecases.ForgejoKey{User: "me", Key: "the key"}
		}
		if err != nil || key != want {
			t.Errorf("%s: %+v, %v", name, key, err)
		}
	}
}

// It runs exactly while qbs works with it.
func TestForgejoRunsWhileItIsConnected(t *testing.T) {
	for name, c := range map[string]struct {
		made       bool
		to         connected
		keep, rest []string
	}{
		"none was made":    {false, "", nil, nil},
		"a user's own":     {false, owned, nil, nil},
		"it is connected":  {true, ours, []string{"start"}, nil},
		"another is":       {true, owned, nil, []string{"stop"}},
		"none is any more": {true, "", nil, []string{"stop"}},
	} {
		t.Run(name, func(t *testing.T) {
			kept, rested := &server{made: c.made}, &server{made: c.made}
			if err := usecases.NewKeepForgejoUseCase(kept, c.to).Execute(t.Context()); err != nil || !slices.Equal(kept.did, c.keep) {
				t.Errorf("keeping it running did %v, %v", kept.did, err)
			}
			if err := usecases.NewRestForgejoUseCase(rested, c.to).Execute(t.Context()); err != nil || !slices.Equal(rested.did, c.rest) {
				t.Errorf("letting it rest did %v, %v", rested.did, err)
			}
		})
	}
}

func TestShowForgejo(t *testing.T) {
	for name, c := range map[string]struct {
		server server
		to     connected
		want   usecases.ShownForgejo
	}{
		"none":              {server{}, "", usecases.ShownForgejo{}},
		"a user's own":      {server{}, owned, usecases.ShownForgejo{Own: owned}},
		"it runs":           {server{made: true, running: true}, ours, usecases.ShownForgejo{Address: ours, User: "me", Connected: true, Running: true, Use: domain.Use{Disk: 7}, Release: domain.Release{Version: "15.0.15"}}},
		"it rests":          {server{made: true}, "", usecases.ShownForgejo{Address: ours, User: "me", Use: domain.Use{Disk: 7}, Release: domain.Release{Version: "15.0.15"}}},
		"it rests, for own": {server{made: true}, owned, usecases.ShownForgejo{Address: ours, User: "me", Own: owned, Use: domain.Use{Disk: 7}, Release: domain.Release{Version: "15.0.15"}}},
	} {
		if got, err := usecases.NewShowForgejoUseCase(&c.server, c.to).Execute(t.Context()); got != c.want || err != nil {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestForgejoPassword(t *testing.T) {
	if refusal, err := usecases.NewChangeForgejoPasswordUseCase(nil).Execute(t.Context(), "short"); refusal == "" || err != nil {
		t.Errorf("a short one: %q, %v", refusal, err)
	}
	// One that the user changed in Forgejo is not passed off as theirs.
	for _, changed := range []bool{false, true} {
		kept := &server{made: true}
		if changed {
			kept.fails = "knows"
		}
		got, err := usecases.NewReadForgejoPasswordUseCase(kept).Execute(t.Context())
		if err != nil || got != (usecases.ReadForgejoPasswordOutput{User: "me", Password: "secret", Changed: changed}) {
			t.Errorf("the password: %+v, %v", got, err)
		}
	}
}
