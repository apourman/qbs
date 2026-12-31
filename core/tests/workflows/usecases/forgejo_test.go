package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	forgejo "github.com/apourman/qbs/core/forgejo/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	sandboxfacts "github.com/apourman/qbs/core/sandboxes/domain"
	sandboxes "github.com/apourman/qbs/core/sandboxes/usecases"
	"github.com/apourman/qbs/core/workflows/usecases"
)

// servers stands for the features the sequences about Forgejo run. The step called refuses says
// no, and the one called fails breaks.
type servers struct {
	ready          sandboxfacts.Ready
	refuses, fails string
	did            []string
	login          projects.Login
	signedIn       bool
}

func (f *servers) step(name string) (string, error) {
	f.did = append(f.did, name)
	switch name {
	case f.refuses:
		return "no", nil
	case f.fails:
		return "", errors.New("it broke")
	}
	return "", nil
}

type (
	showsSandboxes  struct{ *servers }
	setsUpSandboxes struct{ *servers }
	setsUpForgejo   struct{ *servers }
	connects        struct{ *servers }
	disconnects     struct{ *servers }
	rests           struct{ *servers }
)

func (f showsSandboxes) Execute(context.Context) (sandboxes.ShownSandboxes, error) {
	return sandboxes.ShownSandboxes{Ready: f.ready}, nil
}
func (f setsUpSandboxes) Execute(context.Context, sandboxes.SetUpSandboxesInput) (string, error) {
	return f.step("sandboxes")
}
func (f setsUpForgejo) Execute(_ context.Context, in forgejo.SetUpForgejoInput) (forgejo.SetUpForgejoOutput, error) {
	refusal, err := f.step("forgejo")
	key := "key"
	if in.KeepSignIn && f.signedIn {
		key = ""
	}
	return forgejo.SetUpForgejoOutput{Refusal: refusal, Address: "http://127.0.0.1:20001", Key: key}, err
}
func (f connects) Execute(login projects.Login) (string, error) {
	f.login = login
	return f.step("connect")
}
func (f disconnects) Execute() error          { _, err := f.step("disconnect"); return err }
func (f rests) Execute(context.Context) error { _, err := f.step("rest"); return err }

func TestStartForgejo(t *testing.T) {
	for name, c := range map[string]struct {
		f    servers
		did  []string
		says string
	}{
		"from nothing":                {servers{}, []string{"sandboxes", "forgejo", "connect"}, ""},
		"with sandboxes":              {servers{ready: sandboxfacts.Current}, []string{"forgejo", "connect"}, ""},
		"with older ones":             {servers{ready: sandboxfacts.Older}, []string{"forgejo", "connect"}, ""},
		"where sandboxes cannot be":   {servers{refuses: "sandboxes"}, []string{"sandboxes"}, "no"},
		"where they cannot be made":   {servers{fails: "sandboxes"}, []string{"sandboxes"}, "it broke"},
		"beside a user's own":         {servers{ready: sandboxfacts.Current, refuses: "forgejo"}, []string{"forgejo"}, "no"},
		"when Forgejo does not start": {servers{ready: sandboxfacts.Current, fails: "forgejo"}, []string{"forgejo"}, "it broke"},
		"when it cannot be connected": {servers{ready: sandboxfacts.Current, fails: "connect"}, []string{"forgejo", "connect"}, "it broke"},
	} {
		refusal, err := usecases.NewStartForgejoUseCase(showsSandboxes{&c.f}, setsUpSandboxes{&c.f}, setsUpForgejo{&c.f}, connects{&c.f}).Execute(t.Context(), usecases.StartForgejoInput{Report: func(string) {}})
		if err != nil {
			refusal = err.Error()
		}
		if refusal != c.says || !slices.Equal(c.f.did, c.did) {
			t.Errorf("%s: %q, and it did %v", name, refusal, c.f.did)
		}
		if c.says == "" && c.f.login != (projects.Login{Address: "http://127.0.0.1:20001", Token: "key"}) {
			t.Errorf("%s: it is connected with %+v", name, c.f.login)
		}
	}
}

// A project that is saved in the Forgejo that qbs is signed in to already only needs it to run.
func TestStartForgejoKeepsTheSignInItHas(t *testing.T) {
	for name, signedIn := range map[string]bool{"signed in": true, "not yet": false} {
		f := servers{ready: sandboxfacts.Current, signedIn: signedIn}
		refusal, err := usecases.NewStartForgejoUseCase(showsSandboxes{&f}, setsUpSandboxes{&f}, setsUpForgejo{&f}, connects{&f}).Execute(t.Context(), usecases.StartForgejoInput{Report: func(string) {}, KeepSignIn: true})
		want := []string{"forgejo"}
		if !signedIn {
			want = append(want, "connect")
		}
		if refusal != "" || err != nil || !slices.Equal(f.did, want) {
			t.Errorf("%s: %q, %v, and it did %v", name, refusal, err, f.did)
		}
	}
}

// shows says how the Forgejo that comes with qbs stands, and starts and saves note that they ran.
type (
	stands struct {
		*servers
		own string
	}
	begin struct{ *servers }
	saves struct{ *servers }
)

func (s stands) Execute(context.Context) (forgejo.ShownForgejo, error) {
	return forgejo.ShownForgejo{Own: s.own}, nil
}
func (b begin) Execute(context.Context, usecases.StartForgejoInput) (string, error) {
	return b.step("start")
}
func (s saves) Execute(making.SaveProjectInput) (making.SavedProject, error) {
	refusal, err := s.step("save")
	return making.SavedProject{Refusal: refusal}, err
}

func TestSaveInForgejo(t *testing.T) {
	for name, c := range map[string]struct {
		own  string
		f    servers
		did  []string
		says string
	}{
		"the one with qbs":   {"", servers{}, []string{"start", "save"}, ""},
		"a user's own":       {"https://forge", servers{}, []string{"save"}, ""},
		"it cannot be":       {"", servers{refuses: "start"}, []string{"start"}, "no"},
		"it does not start":  {"", servers{fails: "start"}, []string{"start"}, "it broke"},
		"nothing to save":    {"https://forge", servers{refuses: "save"}, []string{"save"}, "no"},
		"the push is failed": {"https://forge", servers{fails: "save"}, []string{"save"}, "it broke"},
	} {
		saved, err := usecases.NewSaveInForgejoUseCase(stands{&c.f, c.own}, begin{&c.f}, saves{&c.f}).Execute(t.Context(), making.SaveProjectInput{Report: func(string) {}})
		refusal := saved.Refusal
		if err != nil {
			refusal = err.Error()
		}
		if refusal != c.says || !slices.Equal(c.f.did, c.did) {
			t.Errorf("%s: %q, and it did %v", name, refusal, c.f.did)
		}
	}
}

func TestOnlyOneForgejoRuns(t *testing.T) {
	for name, c := range map[string]struct {
		f    servers
		did  []string
		says string
	}{
		"a user's own":           {servers{}, []string{"connect", "rest"}, ""},
		"one that is refused":    {servers{refuses: "connect"}, []string{"connect"}, "no"},
		"one that does not work": {servers{fails: "connect"}, []string{"connect"}, "it broke"},
	} {
		refusal, err := usecases.NewUseOwnForgejoUseCase(connects{&c.f}, rests{&c.f}).Execute(projects.Login{})
		if err != nil {
			refusal = err.Error()
		}
		if refusal != c.says || !slices.Equal(c.f.did, c.did) {
			t.Errorf("%s: %q, and it did %v", name, refusal, c.f.did)
		}
	}
	var none servers
	if err := usecases.NewStopUsingForgejoUseCase(disconnects{&none}, rests{&none}).Execute(); err != nil || !slices.Equal(none.did, []string{"disconnect", "rest"}) {
		t.Errorf("none any more: %v, and it did %v", err, none.did)
	}
}
