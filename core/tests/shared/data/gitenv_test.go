package data_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/shared/data"
)

func TestGitEnvironKeepsNothingThatPointsGitElsewhere(t *testing.T) {
	out, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Fatal(err)
	}
	// What git -c was given: settings, which name no repository.
	kept := []string{"GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT"}
	names := strings.Fields(string(out))
	for _, name := range names {
		t.Setenv(name, "1")
	}
	// The user's own choice of settings file stays theirs.
	t.Setenv("GIT_CONFIG_GLOBAL", "1")
	env := data.GitEnviron()
	for _, name := range append(names, "GIT_CONFIG_GLOBAL") {
		want := name == "GIT_CONFIG_GLOBAL" || slices.Contains(kept, name)
		if got := slices.Contains(env, name+"=1"); got != want {
			t.Errorf("%s kept: %v, want %v", name, got, want)
		}
	}
}
