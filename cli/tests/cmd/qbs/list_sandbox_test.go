package qbs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	sandboxfiles "github.com/apourman/qbs/core/sandboxes/data"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
	standins "github.com/apourman/qbs/tools/testkit/sandboxes"
)

// TestRealList has the real program take two items of a project's backlog from the
// chat to the project, each with a sandbox of its own, as somebody does who only uses its page. The
// stand-in for Claude is the chat and the workers. It takes 3 GB of memory and downloads 0.9 GB, so it
// runs only when asked to, as .github/workflows/sandbox.yml does.
func TestRealList(t *testing.T) {
	if os.Getenv("QBS_TEST_SANDBOXES") == "" {
		t.Skip("no real sandbox is started; set QBS_TEST_SANDBOXES=1 on a computer that can run them")
	}
	standIn := standins.Build(t, "claude", "linux") // before HOME changes
	home := t.TempDir()
	own := filepath.Join(home, "q") // the sockets of sandboxes allow no long path
	machine.Home(t, home)
	t.Setenv("QBS_HOME", own)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	machine.Git(t, home, "config", "--global", "user.name", "Sam")
	machine.Git(t, home, "config", "--global", "user.email", "sam@example.com")
	repos := filepath.Join(home, "repos")
	code := filepath.Join(repos, "harbor")
	for name, text := range map[string]string{"main.txt": "one\n", ".gitignore": ".backlog/\n",
		".backlog/items/001-crane.md": "---\ntitle: Add a crane\nstatus: open\n---\n\n!run uname -s | grep -q Linux && echo crane >crane.txt\n" + itsThere + "\n",
		".backlog/items/002-rope.md":  "---\ntitle: Tie a rope to it\nstatus: open\nblocked-by: 001\n---\n\n!run test -f crane.txt && echo rope >rope.txt\n" + itsThere + "\n",
	} {
		path := filepath.Join(code, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	machine.Git(t, code, "init", "-q", "-b", "next")
	machine.Git(t, code, "add", "-A")
	machine.Git(t, code, "commit", "-qm", "Start")

	sandboxes := files.Microsandbox{Dir: filepath.Join(own, "sandboxes")}
	maker := sandboxfiles.NewMaker(sandboxes)
	t.Cleanup(func() {
		if err := maker.Remove(context.Background()); err != nil {
			t.Error("removing everything:", err)
		}
	})
	if err := errors.Join(maker.Fetch(t.Context(), func(int) {}), maker.Prepare(t.Context(), func(int) {}), maker.Try(t.Context()),
		sandboxfiles.Sizes{Path: filepath.Join(home, ".config", "qbs", "sandboxes.json")}.Keep(shared.SandboxSize{Memory: 1, MostMemory: 2, Disk: shared.LeastSandboxDisk})); err != nil {
		t.Fatal(err)
	}

	qbs := startServing(t, program, repos)
	page, err := qbs.letIn()
	if err != nil {
		t.Fatal(err)
	}
	post := func(what string, body map[string]any) {
		t.Helper()
		data, _ := json.Marshal(body)
		if said := machine.Request(page, "POST", "http://localhost/api/lanes/harbor/"+what, string(data)).Body.String(); !strings.Contains(said, `"refusal":""`) {
			t.Fatalf("%s: %s", what, said)
		}
	}
	shows := func(what string) string {
		return machine.Request(page, "GET", "http://localhost/api/lanes/harbor/"+what, "").Body.String()
	}
	comes := func(what string, yes func() bool) {
		t.Helper()
		began := time.Now()
		for deadline := began.Add(5 * time.Minute); !yes(); time.Sleep(200 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("it never came to %s. The chat: %s", what, shows("chat"))
			}
		}
		t.Logf("%s: after %.1f s", what, time.Since(began).Seconds())
	}
	// Nobody is signed in yet, so both sandboxes are made and nothing more happens. The user would sign in
	// now; here the stand-in takes the place of Claude's own command, which then is.
	post("chat", map[string]any{"text": strings.Join([]string{
		lists("1", "crane.txt", "2", "rope.txt"), takes("2", "1"),
		checksAndBringsIn("2", "test -f crane.txt"), when("Worker 2 ended", takes("2")), checksAndBringsIn("3", "test -f rope.txt"),
	}, "\n")})
	post("give", map[string]any{"item": "001-crane"})
	comes("the chat and a worker that are not signed in", func() bool {
		return strings.Contains(shows("chat"), `"help":"sign-in"`) && strings.Contains(shows("items/001-crane"), `"help":"sign-in"`) && strings.Contains(shows("items/001-crane"), `"closing":false`)
	})
	real, err := files.RealPath(code)
	if err != nil {
		t.Fatal(err)
	}
	lane := lanes.Project{Name: "harbor", Code: real}
	for _, name := range []string{lane.ChatSandbox(), lane.Sandbox(1)} {
		if err := errors.Join(sandboxes.Resume(t.Context(), name), sandboxes.Run(t.Context(), name, shared.SandboxCommand{Administrator: true, In: bytes.NewReader(standIn),
			Args: []string{"sh", "-c", "rm -f /usr/local/bin/claude; cat >/usr/local/bin/claude; chmod 755 /usr/local/bin/claude; sync"}}), sandboxes.Stop(t.Context(), name)); err != nil {
			t.Fatal(name, err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".local", "share", "qbs", "sign-ins", "claude", "signed-in"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	post("chat/try-again", map[string]any{})
	item := func(id string) string { return fileIn(t, repos, ".backlog/items/"+id+".md") }
	comes("both items done", func() bool {
		return strings.Contains(item("001-crane"), "status: done") && strings.Contains(item("002-rope"), "status: done")
	})
	if chat := shows("chat"); !strings.Contains(chat, "This item waits for 001, which has to be done first.") {
		t.Errorf("the second one did not wait for the first: %s", chat)
	}
	for _, id := range []string{"001-crane", "002-rope"} {
		if got := item(id); !strings.Contains(got, "## Built by a worker (") {
			t.Errorf("item %s says %s", id, got)
		}
	}
	if fileIn(t, repos, "crane.txt") != "crane" || fileIn(t, repos, "rope.txt") != "rope" {
		t.Error("not both are in the project")
	}
	if log := gitSays(t, code, "log", "--format=%s", "next"); log != "Tie a rope to it\nAdd a crane\nStart" {
		t.Errorf("its history says %s", log)
	}
	// The user asks to see it. The address is one that only this computer reaches.
	post("chat", map[string]any{"text": `!use serve {"command": "exec python3 -m http.server $PORT", "port": 3000}` + "\n!answer"})
	var address *url.URL
	comes("the project at its address", func() bool {
		var shown struct {
			Served struct{ State, Address string }
		}
		if json.Unmarshal([]byte(shows("served")), &shown) != nil || shown.Served.State != "running" {
			return false
		}
		address, err = url.Parse(shown.Served.Address)
		return err == nil
	})
	get := func() (string, error) {
		request, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+address.Port()+"/rope.txt", nil)
		if err != nil {
			return "", err
		}
		request.Host = address.Host
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		if err != nil {
			return "", err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		return strings.TrimSpace(string(body)), err
	}
	if said, err := get(); said != "rope" || err != nil || !strings.HasSuffix(address.Hostname(), ".localhost") || address.Hostname() == "qbs.localhost" {
		t.Errorf("at %s: %q, %v", address, said, err)
	}
	post("served/stop", map[string]any{})
	if said, err := get(); err == nil {
		t.Errorf("after stopping it still answers %q", said)
	}
	made, err := sandboxes.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range made {
		if one.Running && lane.Serves(one.Name) {
			t.Errorf("%s still runs", one.Name)
		}
	}
}
