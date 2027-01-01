package data_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/shared/data"
	"github.com/apourman/qbs/tools/testkit/machine"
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

// Git gets what a project lacks that has only a part of its files by itself, as soon as it reads it.
func TestALookAtAProjectGoesToNoServer(t *testing.T) {
	asked := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		http.Error(w, "no", http.StatusNotFound)
	}))
	defer server.Close()
	home := t.TempDir()
	machine.Home(t, home)
	dir := filepath.Join(home, "part")
	machine.Git(t, home, "init", "-q", dir)
	for name, value := range map[string]string{"remote.origin.url": server.URL + "/part.git", "remote.origin.promisor": "true", "remote.origin.partialclonefilter": "blob:none"} {
		machine.Git(t, dir, "config", name, value)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "refs", "tags", "v1"), []byte(strings.Repeat("12", 20)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, known := range []bool{true, false} { // Git before 2.45 may not know GIT_NO_LAZY_FETCH
		look := exec.Command("git", "for-each-ref", "--format=%(contents)", "refs/tags")
		look.Dir, look.Env = dir, data.GitEnviron()
		if !known {
			look.Env = append(look.Env, "GIT_NO_LAZY_FETCH=0")
		}
		if said, err := look.CombinedOutput(); err == nil || asked > 0 {
			t.Errorf("it asked %d times, %v\n%s", asked, err, said)
		}
	}
}
