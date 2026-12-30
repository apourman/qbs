package qbs_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	sandboxfiles "github.com/apourman/qbs/core/sandboxes/data"
	files "github.com/apourman/qbs/core/shared/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// TestForgejo has the real program start the Forgejo that comes with it, as somebody who
// presses the button does, and end it again in each way that qbs can end. It takes 1 GB of
// memory, so it runs only when asked to, as .github/workflows/sandbox.yml does.
func TestForgejo(t *testing.T) {
	if os.Getenv("QBS_TEST_SANDBOXES") == "" {
		t.Skip("no real sandbox is started; set QBS_TEST_SANDBOXES=1 on a computer that can run them")
	}
	home := t.TempDir()
	own := filepath.Join(home, "q") // the sockets of sandboxes allow no long path
	machine.Home(t, home)
	t.Setenv("QBS_HOME", own)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	machine.Git(t, home, "config", "--global", "user.name", "Sam")
	machine.Git(t, home, "config", "--global", "user.email", "sam@example.com")
	repos := filepath.Join(home, "repos")
	if err := os.MkdirAll(repos, 0o700); err != nil {
		t.Fatal(err)
	}
	// The sandboxes are ready but for the starting image, which Forgejo does not use.
	sandboxes := files.Microsandbox{Dir: filepath.Join(own, "sandboxes")}
	maker := sandboxfiles.NewMaker(sandboxes)
	t.Cleanup(func() {
		if err := maker.Remove(context.Background()); err != nil {
			t.Error("removing everything:", err)
		}
	})
	if err := maker.Fetch(t.Context(), func(int) {}); err != nil {
		t.Fatal(err)
	}
	if err := sandboxes.Use(files.InUse{Program: "program-" + sandboxfiles.Version, Image: "none"}); err != nil {
		t.Fatal(err)
	}

	// This one asks the computer whether it can run Forgejo, as a release does.
	released := sync.OnceValues(func() (string, error) {
		return build(version, usual.url, taken, nil, "-X main.canRunForgejo=")
	})
	var qbs *app
	var page http.Handler
	start := func() {
		t.Helper()
		qbs = startServing(t, released, repos)
		var err error
		if page, err = qbs.letIn(); err != nil {
			t.Fatal(err)
		}
	}
	type shown struct {
		Address, Problem, Own string
		Connected, Running    bool
	}
	show := func() (now shown) {
		t.Helper()
		if err := json.Unmarshal(machine.Request(page, "GET", "http://localhost/api/forgejo", "").Body.Bytes(), &now); err != nil {
			t.Fatal(err)
		}
		return now
	}
	post := func(path, body string) string {
		t.Helper()
		return machine.Request(page, "POST", "http://localhost"+path, body).Body.String()
	}
	account := func() string {
		t.Helper()
		var setup struct {
			Forgejo struct{ Account, Problem string }
		}
		if err := json.Unmarshal(machine.Request(page, "GET", "http://localhost/api/setup", "").Body.Bytes(), &setup); err != nil {
			t.Fatal(err)
		}
		return setup.Forgejo.Account + setup.Forgejo.Problem
	}

	began := time.Now()
	step := func(what string) {
		t.Logf("%s: after %.1f s", what, time.Since(began).Seconds())
		began = time.Now()
	}
	start()
	// Without any setup: the first project has Forgejo made, started and connected.
	if said := machine.Request(page, "GET", "http://localhost/api/setup", "").Body.String(); !strings.Contains(said, `"code":"qbs","chosen":false`) {
		t.Fatalf("nothing was chosen, and Setup says %s", said)
	}
	if said := post("/api/projects", `{"name":"Recipe box","about":"Keeps our recipes.","first":[],"code":"qbs"}`); !strings.Contains(said, `"project":"recipe-box"`) || strings.Contains(said, `"failed"`) {
		t.Fatal(said)
	}
	step("made a first project")
	first := show()
	if !first.Connected || !first.Running || first.Problem != "" || account() != "me" {
		t.Fatalf("after pressing the button it is %+v, with the account %q", first, account())
	}
	key := filepath.Join(home, ".config", "qbs", "forgejo-token")
	token, err := os.ReadFile(key)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(key); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("others can read the key: %v, %v", info, err)
	}
	code := filepath.Join(repos, "recipe-box")
	if origin := gitSays(t, code, "remote", "get-url", "origin"); origin != first.Address+"/me/recipe-box.git" {
		t.Errorf("the project's origin is %s", origin)
	}
	// Password and key are made inside the sandbox, whose logs must hold neither.
	var signIn struct{ Password string }
	if err := json.Unmarshal(machine.Request(page, "GET", "http://localhost/api/forgejo/password", "").Body.Bytes(), &signIn); err != nil || signIn.Password == "" {
		t.Fatal("no password:", err)
	}
	if err := filepath.WalkDir(filepath.Join(own, "sandboxes"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || !strings.HasSuffix(path, ".log") {
			return nil
		}
		said, err := os.ReadFile(path)
		for what, secret := range map[string]string{"password": signIn.Password, "key": strings.TrimSpace(string(token))} {
			if strings.Contains(string(said), secret) {
				t.Errorf("the %s is in %s", what, path)
			}
		}
		return err
	}); err != nil {
		t.Log("not every log was read:", err)
	}
	arrived := func(when, repository, branch, head string, within time.Duration) {
		t.Helper()
		// Forgejo does part of its work on a push after it has answered.
		for deadline := time.Now().Add(within); ; time.Sleep(200 * time.Millisecond) {
			said, status := api(t, first.Address, strings.TrimSpace(string(token)), "GET", "/repos/me/"+repository+"/branches/"+branch, nil)
			if commit, ok := said["commit"].(map[string]any); status == http.StatusOK && ok && commit["id"] == head {
				return
			}
			if time.Now().After(deadline) {
				t.Errorf("%s Forgejo has %d, %v", when, status, said)
				return
			}
		}
	}
	saved := func(when string) {
		t.Helper()
		arrived(when, "recipe-box", "main", gitSays(t, code, "rev-parse", "HEAD"), 20*time.Second)
	}
	// push is a git push as the user types it, with nobody there to answer.
	push := func() (string, error) {
		cmd := exec.Command("git", "push")
		cmd.Dir, cmd.Env = code, append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
		said, err := cmd.CombinedOutput()
		return string(said), err
	}
	saved("after making a project")

	machine.Git(t, code, "commit", "-q", "--allow-empty", "-m", "one of my own")
	if said, err := push(); err != nil {
		t.Errorf("a git push asks for something while qbs runs: %v\n%s", err, said)
	}
	saved("after a git push")

	// What a worker brought in goes by itself.
	machine.Git(t, code, "switch", "-q", "next")
	machine.Git(t, code, "commit", "-q", "--allow-empty", "-m", "Built "+lanes.ByWorker+"claude).")
	arrived("a minute after work was brought in", "recipe-box", "next", gitSays(t, code, "rev-parse", "HEAD"), time.Minute)
	machine.Git(t, code, "switch", "-q", "main")
	step("sent brought work")

	// A project that was only on this computer moves there.
	only := filepath.Join(repos, "only-here")
	machine.Git(t, home, "init", "-q", "-b", "trunk", only)
	if err := os.MkdirAll(filepath.Join(only, ".backlog"), 0o700); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, only, "commit", "-q", "--allow-empty", "-m", "it was only here")
	if said := post("/api/copies/only-here/save", "{}"); said != nothingWrong {
		t.Fatal(said)
	}
	arrived("after it was moved there", "only-here", "trunk", gitSays(t, only, "rev-parse", "HEAD"), 20*time.Second)
	if said := machine.Request(page, "GET", "http://localhost/api/copies/only-here", "").Body.String(); !strings.Contains(said, `"in":"forgejo","qbs":true,"unsent":0,"problem":"","unreachable":""`) {
		t.Errorf("its page says %s", said)
	}
	step("moved a project there")
	gone := func(when string) {
		t.Helper()
		if _, err := http.Get(first.Address); err == nil {
			t.Errorf("%s Forgejo still runs", when)
		}
	}

	if runtime.GOOS != "windows" {
		if err := qbs.cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		_ = qbs.cmd.Wait() // its code says that it was interrupted
		qbs.ended = true
		gone("after Ctrl+C")
		step("ended with Ctrl+C")
		start()
		if got := account(); got != "me" || show().Address != first.Address {
			t.Errorf("after starting again there is %q, at %s", got, show().Address)
		}
		saved("after starting again")
		step("started again")
	}
	qbs.kill()
	start()
	if got := account(); got != "me" {
		t.Errorf("after qbs was killed there is %q", got)
	}
	saved("after qbs was killed")
	qbs.stop(t)
	gone("after qbs was told to stop")
	// Any program can answer on the port now, and a git push must send it no key.
	var signed atomic.Int32
	address := strings.TrimPrefix(first.Address, "http://")
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	another := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			signed.Add(1)
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="Forgejo"`)
		http.Error(w, "sign in", http.StatusUnauthorized)
	})}
	go func() { _ = another.Serve(listener) }()
	machine.Git(t, code, "commit", "-q", "--allow-empty", "-m", "while qbs is off")
	if said, err := push(); err == nil || signed.Load() != 0 {
		t.Errorf("while qbs is off a git push sent the key %d times: %v\n%s", signed.Load(), err, said)
	}
	if err := another.Close(); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, code, "reset", "-q", "--hard", "HEAD~1")
	step("killed, started and stopped")

	// Somebody connects a Forgejo of their own.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"login":"sam"}`)) }))
	defer other.Close()
	start()
	if said := post("/api/setup/forgejo", `{"address":"`+other.URL+`","token":"theirs"}`); said != nothingWrong {
		t.Fatal(said)
	}
	gone("beside a user's own")
	if now := show(); now.Own != other.URL || now.Connected {
		t.Errorf("beside a user's own it is %+v", now)
	}
	if said := post("/api/forgejo/start", "{}"); !strings.Contains(said, "starts no second one") {
		t.Errorf("starting a second one: %s", said)
	}
	if said := post("/api/setup/disconnect-forgejo", "{}"); said != nothingWrong {
		t.Fatal(said)
	}
	if said := post("/api/forgejo/start", "{}"); said != nothingWrong || account() != "me" {
		t.Errorf("going back to it: %s, with %q", said, account())
	}
	qbs.stop(t)

	// It goes on beside the qbs that an update from the page installs, and ends with that one.
	publishNewest(t)
	older := install(t, version)
	qbs = startServing(t, older.bin, repos)
	b := qbs.Browser()
	qbs.Get(b, qbs.Opened)
	qbs.Get(b, "/api/setup") // answers once Forgejo runs
	m := midUpdate{serving: qbs, browser: b}
	m.post("/api/update-check", "{}")
	m.post("/api/update", `{"version":"`+newest+`"}`)
	m.untilSays(`"restart":"` + newest + `"`)
	_, said := m.post("/api/restart", "{}")
	var answer struct{ Ticket string }
	if err := json.Unmarshal([]byte(said), &answer); err != nil {
		t.Fatalf("%v in %s", err, said)
	}
	b.Timeout = 30 * time.Second
	if status, _, _ := qbs.Get(b, "/api/update"); status != http.StatusForbidden { // it lets browsers in anew
		t.Errorf("the new qbs did not take over: %d", status)
	}
	if _, err := http.Get(first.Address); err != nil {
		t.Errorf("after an update Forgejo does not run: %v", err)
	}
	qbs.Get(b, "/?ticket="+answer.Ticket)
	if status, _, _ := qbs.Get(b, "/api/setup"); status != http.StatusOK { // answers once the new one uses Forgejo
		t.Errorf("the new qbs says %d", status)
	}
	qbs.stop(t)
	gone("after the new qbs was told to stop")
	step("updated qbs from the page")
}
