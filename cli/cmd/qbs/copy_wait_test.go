package main

// These need what only package main has: beforeLookingAgain, the pause before a new
// project looks again for its code on GitHub. The real program waits 3 seconds each of
// up to 10 times, which would add a minute to every run of the tests.
// docs/adr/0001-project-structure.md names them.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	overviewpage "github.com/apourman/qbs/app/overview/presentation"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// newComputer is a computer whose new projects do not wait.
func newComputer(t *testing.T) *machine.Computer {
	c := machine.New(t, func(forgejo http.Handler) string {
		server := httptest.NewServer(forgejo)
		t.Cleanup(server.Close)
		return server.URL
	})
	wait, usual := beforeLookingAgain, usualForgejo
	beforeLookingAgain, usualForgejo = 0, c.URL
	t.Cleanup(func() { beforeLookingAgain, usualForgejo = wait, usual })
	qbs := commands()
	c.Page = overviewpage.Handler(overviewPage(qbs.InitWorkspace, qbs.Backlog.FindBacklog, qbs.Notes.FindNotes, c.Path("repos"), wireSandboxes(), wireLanes(wireSandboxes())))
	return c
}

func TestNewProjectDropsACopySwitchedOffAfterAFailure(t *testing.T) {
	c := newComputer(t)
	c.Refused = 1000
	if steps, last := c.Create(machine.RecipeBox); steps[len(steps)-1] != "github failed" || c.Mirrors["recipe-box"] == "" {
		t.Fatalf("got %v, then %v", steps, last)
	}
	body := strings.Replace(machine.RecipeBox, `"copy":true`, `"copy":false`, 1)
	if steps, last := c.Create(body); steps[len(steps)-1] != "work done" || c.Mirrors["recipe-box"] != "" {
		t.Errorf("got %v, then %v; still copied to %q", steps, last, c.Mirrors["recipe-box"])
	}
}

func TestNewProjectWaitsForGitHubToTakeTheKey(t *testing.T) {
	c := newComputer(t)
	c.Refused = 2
	if steps, last := c.Create(machine.RecipeBox); strings.Join(steps, ", ") != machine.AllDone {
		t.Errorf("got %v, then %v", steps, last)
	}
	c = newComputer(t)
	c.Refused = 1000
	if steps, last := c.Create(machine.RecipeBox); steps[len(steps)-1] != "github failed" || !strings.HasSuffix(last["text"], "to GitHub: git@github.com: Permission denied (publickey).") {
		t.Errorf("got %v, then %v", steps, last)
	}
}
