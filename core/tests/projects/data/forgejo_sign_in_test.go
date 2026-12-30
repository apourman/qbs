package data_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/projects/data"
	projects "github.com/apourman/qbs/core/projects/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// Where a computer may have no SSH key for Forgejo, a project whose code went there
// takes later work by itself, with the token from its file.
func TestForgejoProjectPushesLaterWithoutAPassword(t *testing.T) {
	c := machine.New(t, func(forgejo http.Handler) string {
		server := httptest.NewServer(forgejo)
		t.Cleanup(server.Close)
		return server.URL
	})
	// Git may ask nobody.
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv("GIT_ASKPASS", "")
	t.Setenv("SSH_ASKPASS", "")
	web := strings.Replace(c.URL, "127.0.0.1", "localhost", 1)
	machine.Git(t, c.Home, "config", "--global", "forgejo.url", web)
	// Someone who has Git keep passwords in a file did not ask for the token to be there.
	machine.Git(t, c.Home, "config", "--global", "credential.helper", "store")
	theirs := c.Read(".gitconfig")
	dir := c.Path("repos", "box")
	machine.Git(t, c.Home, "init", "-q", "-b", "main", dir)
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: start the project")

	forgejo := data.Forgejo{TokenFile: c.Path(".config", "qbs", "forgejo-token"), SignsIn: true}
	repository, err := forgejo.Create("box", "A box.")
	if err != nil {
		t.Fatal(err)
	}
	if want := web + "/me/box.git"; repository.Address != want {
		t.Fatalf("the project would reach it at %q, want %q", repository.Address, want)
	}
	if found, err := forgejo.Repository("box"); err != nil || found.Address != repository.Address {
		t.Errorf("found again at %q, %v", found.Address, err)
	}
	for range 2 { // New project can be tried again
		if err := forgejo.Push(dir, repository); err != nil {
			t.Fatal(err)
		}
	}
	machine.Git(t, dir, "remote", "add", "origin", repository.Address)

	push := func(message string) (string, error) {
		machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", message)
		return gitTries(dir, "push", "origin", "main")
	}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the proxy was sent %s %s", r.Method, r.URL)
		http.Error(w, "no", http.StatusBadGateway)
	}))
	defer proxy.Close()
	t.Setenv("http_proxy", proxy.URL)
	t.Setenv("no_proxy", "")
	if out, err := push("feat: later work"); err != nil {
		t.Fatalf("a later push: %v\n%s", err, out)
	}
	if got := machine.Git(t, c.Path("forge", "me", "box.git"), "log", "-1", "--format=%s", "main"); strings.TrimSpace(got) != "feat: later work" {
		t.Errorf("Forgejo has %q", got)
	}
	if config := c.Read("repos", "box", ".git", "config"); strings.Contains(config, machine.ForgejoToken) {
		t.Errorf("the token was kept:\n%s", config)
	}
	if now := c.Read(".gitconfig"); now != theirs {
		t.Errorf("the user's own settings changed:\n%s", now)
	}
	if kept, err := os.ReadFile(c.Path(".git-credentials")); err == nil {
		t.Errorf("Git kept %q", kept)
	}

	// Disconnecting deletes the token. Git is then left to ask, and is given no empty password.
	if err := os.Rename(forgejo.TokenFile, forgejo.TokenFile+".gone"); err != nil {
		t.Fatal(err)
	}
	if out, err := push("feat: after disconnecting"); err == nil || !strings.Contains(out, "could not read Username") {
		t.Errorf("without a token Git was not left to ask: %v\n%s", err, out)
	}
	if err := os.Rename(forgejo.TokenFile+".gone", forgejo.TokenFile); err != nil {
		t.Fatal(err)
	}

	// The token in the file belongs to the Forgejo that is connected now.
	machine.Git(t, c.Home, "config", "--global", "forgejo.url", "https://git.example.invalid")
	if out, err := push("feat: more work"); err == nil {
		t.Errorf("the token went to a Forgejo that is not connected any more:\n%s", out)
	}
}

// gitTries is machine.Git for what may fail.
func gitTries(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	return string(out), err
}

// The Forgejo that comes with qbs may be sent the token only while it runs, which Git
// cannot know, so a project's settings get no sign-in for it.
func TestForgejoThatComesWithQbsIsNotSignedInTo(t *testing.T) {
	c := machine.New(t, func(forgejo http.Handler) string {
		server := httptest.NewServer(forgejo)
		t.Cleanup(server.Close)
		return server.URL
	})
	dir := c.Path("repos", "box")
	machine.Git(t, c.Home, "init", "-q", "-b", "main", dir)
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: start the project")
	forgejo := data.Forgejo{TokenFile: c.Path(".config", "qbs", "forgejo-token"), SignsIn: true,
		WithoutSSH: func(address string) bool { return address == c.URL }}
	if _, err := forgejo.Create("box", "A box."); err != nil {
		t.Fatal(err)
	}
	if err := forgejo.Push(dir, projects.Repository{Name: "me/box", Address: c.URL + "/me/box.git"}); err != nil {
		t.Fatal(err)
	}
	if config := c.Read("repos", "box", ".git", "config"); strings.Contains(config, "credential") {
		t.Errorf("Git would send the token whether or not it runs:\n%s", config)
	}
}
