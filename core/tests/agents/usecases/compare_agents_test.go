package usecases_test

import (
	"path/filepath"
	"testing"

	agents "github.com/apourman/qbs/core/agents/domain"
	app "github.com/apourman/qbs/core/agents/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestCompareAgents(t *testing.T) {
	catalog := catalogOf{
		Version: 1,
		Models:  map[string]agents.ModelProfile{"fast": {Codex: "c", OpenCode: "o", Claude: "a"}},
		Agents: []agents.Agent{{Name: "reviewer", Description: "Reviews.", Model: "fast", Reasoning: "low",
			Permission: "read-only", Tools: []string{"read"}, Isolation: "shared", Prompt: "Review."}},
		Retired: []string{"merger"},
	}
	targets := dirs{agents.Codex: "codex", agents.Claude: "claude"}
	reviewer, retired := filepath.Join("claude", "reviewer.md"), filepath.Join("claude", "merger.md")
	current, behind := shared.Part{Installed: true}, shared.Part{Installed: true, Behind: true}
	for name, c := range map[string]struct {
		change func(memory)
		want   shared.Part
	}{
		"as installed":    {func(memory) {}, current},
		"older":           {func(m memory) { m[reviewer] = append(m[reviewer], "Older.\n"...) }, behind},
		"missing":         {func(m memory) { delete(m, reviewer) }, behind},
		"one to retire":   {func(m memory) { m[retired] = m[reviewer] }, behind},
		"never installed": {func(m memory) { clear(m) }, shared.Part{}},
		"the user's own": {func(m memory) {
			m[reviewer], m[retired] = []byte("mine\n"), []byte("mine\n")
		}, current},
		"a link of the user's": {func(m memory) { m[reviewer] = nil }, current},
	} {
		store := memory{}
		if _, err := app.NewInstallAgentsUseCase(catalog, targets, store).Execute(); err != nil {
			t.Fatal(err)
		}
		c.change(store)
		if got, err := app.NewCompareAgentsUseCase(catalog, targets, store).Execute(); err != nil || got.Installed != c.want.Installed || got.Behind != c.want.Behind {
			t.Errorf("%s: got %+v, %v, want %+v", name, got, err, c.want)
		}
	}
}
