package usecases_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

// has is an agent with one model.
type has struct {
	lanes.Agent
	name  string
	model lanes.Model
}

func (h has) Name() string          { return h.name }
func (h has) Models() []lanes.Model { return []lanes.Model{h.model} }

var three = lanes.Agents{has{name: "Claude", model: lanes.Model{Name: "opus"}}, has{name: "Codex", model: lanes.Model{Name: "gpt"}}, has{name: "OpenCode", model: lanes.Model{Name: "hy", Free: true}}}

// known is what is kept of the accounts and of one project.
type known struct {
	*shelf
	signedIn []string
	free     bool
}

func (k *known) Account(name string) (account lanes.Account, err error) {
	if slices.Contains(k.signedIn, name) {
		account.SignedIn = time.Now()
	}
	return account, nil
}
func (k *known) FreeModels(lanes.Project) (bool, error)             { return k.free, nil }
func (k *known) SaveFreeModels(_ lanes.Project, allowed bool) error { k.free = allowed; return nil }

func TestWorkGoesToTheUsualAgentAndToThoseTheUserWants(t *testing.T) {
	for name, c := range map[string]struct {
		signedIn []string
		free     bool
		ready    string
	}{
		"nothing yet":        {nil, false, "Claude"},
		"both signed in":     {[]string{"Claude", "Codex"}, false, "Claude Codex"},
		"only Codex":         {[]string{"Codex"}, false, "Claude Codex"},
		"free models may":    {nil, true, "Claude OpenCode"},
		"everybody is there": {[]string{"Claude", "Codex"}, true, "Claude Codex OpenCode"},
	} {
		var ready []string
		for _, one := range usecases.NewShowAgentsUseCase(&known{signedIn: c.signedIn, free: c.free}, three).Execute(harbor) {
			ready = append(ready, one.Name)
		}
		if got := strings.Join(ready, " "); got != c.ready {
			t.Errorf("%s: %s are ready", name, got)
		}
	}
}

func TestTheModelSaysWhoWorksAndAFreeOneHasToBeAllowed(t *testing.T) {
	kept := &known{shelf: &shelf{}}
	start := func(model string) usecases.StartWorkerResult {
		t.Helper()
		started, err := usecases.NewStartWorkerUseCase(kept, &crew{}, three, nil).Execute(usecases.StartWorkerInput{Project: harbor, Title: "A crane", Model: model})
		if err != nil {
			t.Fatal(err)
		}
		return started
	}
	for model, who := range map[string]string{"": "Claude", "opus": "Claude", "gpt": "Codex", "gemini": "", "hy": ""} {
		if started := start(model); started.Worker.Agent != who || (started.Refusal == "") != (who != "") {
			t.Errorf("with the model %q: %+v", model, started)
		}
	}
	kept.free = true
	if started := start("hy"); started.Worker.Agent != "OpenCode" {
		t.Errorf("once it is allowed: %+v", started)
	}
}

// ends notes whom it ends.
type ends struct {
	lanes.Shift
	ended []string
}

func (e *ends) End(_ lanes.Project, id string) { e.ended = append(e.ended, id) }

func TestFreeModelsEndWhenTheUserTurnsThemOff(t *testing.T) {
	kept := &known{shelf: &shelf{workers: []lanes.Worker{{ID: "1", Model: "opus"}, {ID: "2", Model: "hy"}, {ID: "3"}}}, free: true}
	shift := &ends{}
	allow := usecases.NewAllowFreeModelsUseCase(kept, shift, three)
	for _, on := range []bool{true, false} {
		if err := allow.Execute(usecases.AllowFreeModelsInput{Project: harbor, Allow: on}); err != nil || kept.free != on {
			t.Fatalf("allowed: %v, %v", kept.free, err)
		}
	}
	if !slices.Equal(shift.ended, []string{"2"}) {
		t.Errorf("it ended %v", shift.ended)
	}
}
