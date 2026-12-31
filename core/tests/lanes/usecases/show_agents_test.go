package usecases_test

import (
	"slices"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

// second is an agent beside the usual one.
type second struct{ lanes.Agent }

func (second) Name() string          { return "Codex" }
func (second) Models() []lanes.Model { return []lanes.Model{{Name: "gpt", For: "most work"}} }

type usual struct{ agent }

func (usual) Models() []lanes.Model { return []lanes.Model{{Name: "opus", For: "hard problems"}} }

type signedInTo struct {
	lanes.Lanes
	names []string
}

func (s signedInTo) Account(name string) (account lanes.Account, err error) {
	if slices.Contains(s.names, name) {
		account.SignedIn = time.Now()
	}
	return account, nil
}

func TestWorkGoesToTheUsualAgentAndToThoseTheUserSignedInTo(t *testing.T) {
	agents := lanes.Agents{usual{}, second{}}
	for name, c := range map[string]struct{ signedIn, ready []string }{
		"to nobody": {nil, []string{"Claude"}},
		"to both":   {[]string{"Claude", "Codex"}, []string{"Claude", "Codex"}},
		"to one":    {[]string{"Codex"}, []string{"Claude", "Codex"}},
	} {
		var ready []string
		for _, one := range usecases.NewShowAgentsUseCase(signedInTo{names: c.signedIn}, agents).Execute() {
			ready = append(ready, one.Name)
		}
		if !slices.Equal(ready, c.ready) {
			t.Errorf("signed in %s: %v are ready", name, ready)
		}
	}

	// The model says who works.
	for model, who := range map[string]string{"": "Claude", "opus": "Claude", "gpt": "Codex", "gemini": ""} {
		kept := &shelf{}
		started, err := usecases.NewStartWorkerUseCase(kept, &crew{}, agents, nil).Execute(usecases.StartWorkerInput{Project: harbor, Title: "A crane", Model: model})
		if err != nil || started.Worker.Agent != who || (started.Refusal == "") != (who != "") {
			t.Errorf("with the model %q: %+v, %v", model, started, err)
		}
	}
}
