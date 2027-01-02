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
func (k *known) FreeModels(lanes.Project) (bool, error) { return k.free, nil }
func (k *known) SaveFreeModels(_ lanes.Project, allowed bool) error {
	k.free = allowed
	return nil
}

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
