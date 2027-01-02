package qbs

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// forgejoAPIDirs returns a HOME that holds a token, a repository whose
// forgejo.url is url, and git to run in that repository.
func forgejoAPIDirs(t *testing.T, url string) (home, repo string, git func(...string)) {
	t.Helper()
	home, repo = t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config/qbs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config/qbs/forgejo-token"), []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git = func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "forgejo.url", url)
	return home, repo, git
}

// Elsewhere than on Windows, which keeps no permission bits and leaves a user's folder to
// them, a token that others can read stays unsent.
func TestForgejoAPIRefusesATokenOthersCanRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission bits that would let others read the token")
	}
	sent := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent = true }))
	defer server.Close()
	home, repo, _ := forgejoAPIDirs(t, server.URL)
	if err := os.Chmod(filepath.Join(home, ".config/qbs/forgejo-token"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := forgejoAPI(t, home, repo, "GET", "/api/v1/version").CombinedOutput(); err == nil || sent || !strings.Contains(string(out), "chmod 600") {
		t.Errorf("sent %v: %v\n%s", sent, err, out)
	}
}

// The Forgejo that comes with qbs gets the token only while qbs says that it runs: any program
// can answer on its port while it is off.
func TestForgejoAPISendsTheKeyOfTheForgejoWithQbsOnlyWhileItRuns(t *testing.T) {
	sent := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent++ }))
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	home, repo, git := forgejoAPIDirs(t, server.URL)
	saved, bin := filepath.Join(home, ".qbs", "forgejo", "data"), t.TempDir()
	if err := os.MkdirAll(saved, 0o700); err != nil {
		t.Fatal(err)
	}
	account := filepath.Join(saved, "account.json")
	if err := os.WriteFile(account, []byte(`{"port":`+port+`,"user":"me","password":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// A qbs that knows the port it is asked about, and whether that Forgejo runs.
	runs := filepath.Join(bin, "runs")
	qbs := "#!/bin/sh\n[ \"$1 $2\" = 'git-credential get' ] || exit 2\ngrep -qx 'host=127.0.0.1:" + port + "' || exit 3\n[ -f \"$(dirname \"$0\")/runs\" ] && printf 'username=me\\npassword=secret\\n'\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "qbs"), []byte(qbs), 0o755); err != nil {
		t.Fatal(err)
	}
	call := func(url string) (string, error) {
		git("config", "forgejo.url", url)
		cmd := forgejoAPI(t, home, repo, "GET", "/api/v1/version")
		cmd.Env = append(cmd.Env, "QBS_HOME=", "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	for _, url := range []string{server.URL, "http://localhost:" + port} {
		if out, err := call(url); err == nil || sent != 0 || !strings.Contains(out, "not running") {
			t.Errorf("%s while it is off: sent %d, %v\n%s", url, sent, err, out)
		}
	}
	if err := os.WriteFile(runs, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := call(server.URL); err != nil || sent != 1 {
		t.Errorf("while it runs: sent %d, %v\n%s", sent, err, out)
	}
	// A file that does not say which port is no reason to send it.
	if err := os.WriteFile(account, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := call(server.URL); err == nil || sent != 1 {
		t.Errorf("with an account that cannot be read: sent %d, %v\n%s", sent, err, out)
	}
}

// forgejoAPI returns ship-staged's forgejo-api.sh, ready to run with args in
// repo and with home as HOME.
func forgejoAPI(t *testing.T, home, repo string, args ...string) *exec.Cmd {
	t.Helper()
	script, err := filepath.Abs(".agents/skills/ship-staged/forgejo-api.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", append([]string{script}, args...)...)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "HOME="+home)
	return cmd
}

// TestForgejoAPICreatesRepoBeforeOrigin runs ship-staged's forgejo-api.sh the
// way new-project does: in a fresh repository with no origin, it sends an
// absolute API path to forgejo.url with the token. Once origin names another
// host, the same call is refused before the token leaves.
func TestForgejoAPICreatesRepoBeforeOrigin(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		io.WriteString(w, `{"ssh_url": "ssh://git@127.0.0.1:2222/me/demo.git"}`)
	}))
	defer server.Close()

	home, repo, git := forgejoAPIDirs(t, server.URL)
	call := func() (string, error) {
		cmd := forgejoAPI(t, home, repo, "POST", "/api/v1/user/repos")
		cmd.Stdin = strings.NewReader(`{"name": "demo"}`)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	out, err := call()
	if err != nil {
		t.Fatalf("create with no origin: %v\n%s", err, out)
	}
	want := `POST /api/v1/user/repos token secret {"name": "demo"}`
	if len(got) != 1 || got[0] != want {
		t.Fatalf("server got %q, want [%q]", got, want)
	}

	git("remote", "add", "origin", "https://github.com/me/demo.git")
	if out, err := call(); err == nil {
		t.Fatalf("call with origin on another host succeeded:\n%s", out)
	}
	if len(got) != 1 {
		t.Errorf("token sent although origin is on another host: %q", got[1:])
	}
}

// TestForgejoAPIEditsARelease sends forgejo-api.sh a PATCH, as Promote does to
// put "What's new" on a release: its body must arrive.
func TestForgejoAPIEditsARelease(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.Path + " " + string(body)
	}))
	defer server.Close()

	home, repo, git := forgejoAPIDirs(t, server.URL)
	git("remote", "add", "origin", server.URL+"/me/demo.git")
	cmd := forgejoAPI(t, home, repo, "PATCH", "/releases/7")
	cmd.Stdin = strings.NewReader(`{"body": "notes"}`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("edit: %v\n%s", err, out)
	}
	if want := `PATCH /api/v1/repos/me/demo/releases/7 {"body": "notes"}`; got != want {
		t.Errorf("server got %q, want %q", got, want)
	}
}

// TestForgejoAPIReachesLocalhostAt127 gives forgejo-api.sh a localhost address
// while a proxy is set and another server holds the same port on ::1. The call
// must reach the server at 127.0.0.1, and only that one.
func TestForgejoAPIReachesLocalhostAt127(t *testing.T) {
	var mu sync.Mutex
	var got []string
	record := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, name+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		}
	}
	forgejo := httptest.NewServer(record("forgejo"))
	defer forgejo.Close()
	proxy := httptest.NewServer(record("proxy"))
	defer proxy.Close()
	_, port, err := net.SplitHostPort(forgejo.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	// Without ::1 on this computer, only the proxy is left to check.
	if listener, err := net.Listen("tcp6", "[::1]:"+port); err == nil {
		other := &http.Server{Handler: record("::1")}
		go other.Serve(listener)
		defer other.Close()
	} else {
		t.Logf("not listening on ::1: %v", err)
	}

	home, repo, _ := forgejoAPIDirs(t, "http://localhost:"+port)
	cmd := forgejoAPI(t, home, repo, "GET", "/api/v1/version")
	cmd.Env = append(cmd.Env, "http_proxy="+proxy.URL, "no_proxy=", "NO_PROXY=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("call: %v\n%s", err, out)
	}

	mu.Lock()
	defer mu.Unlock()
	want := "forgejo /api/v1/version token secret"
	if len(got) != 1 || got[0] != want {
		t.Errorf("requests = %q, want [%q]", got, want)
	}
}

// TestForgejoAPISendsTheTokenOnlyToAddressesQbsAccepts gives forgejo-api.sh
// addresses with a proxy that records whatever is sent. A refused address must
// send nothing, and an https one must still get through.
func TestForgejoAPISendsTheTokenOnlyToAddressesQbsAccepts(t *testing.T) {
	var mu sync.Mutex
	var got []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, r.Method+" "+r.Host)
	}))
	defer proxy.Close()

	send := func(url string) (sent []string, out string) {
		home, repo, _ := forgejoAPIDirs(t, url)
		cmd := forgejoAPI(t, home, repo, "GET", "/api/v1/version")
		cmd.Env = append(cmd.Env, "http_proxy="+proxy.URL, "https_proxy="+proxy.URL, "no_proxy=", "NO_PROXY=")
		output, _ := cmd.CombinedOutput()
		mu.Lock()
		defer mu.Unlock()
		sent, got = got, nil
		return sent, string(output)
	}

	for _, url := range []string{
		"localhost:3000",
		"forge.invalid",
		"ssh://forge.invalid",
		"http://forge.invalid",
		"http://forge.invalid/x:https://",
		"http://localhost.invalid",
		"http://127.0.0.1.invalid",
		"http://localhost@forge.invalid",
		"http://localhost\\@forge.invalid",
		"https://me:secret@forge.invalid",
		"https://forge.invalid?x",
		"https://forge.invalid#x",
		"https://{forge,other}.invalid",
		"https://:3000",
	} {
		if sent, out := send(url); len(sent) != 0 || !strings.Contains(out, "forgejo-api: ") {
			t.Errorf("%q: sent %q, output %q, want a refusal and nothing sent", url, sent, out)
		}
	}
	// curl must take brackets as written, never as a range of addresses.
	for _, url := range []string{"https://forge[a-c].invalid", "https://forge.invalid:[1-3]", "https://[a-c]"} {
		if sent, out := send(url); len(sent) != 0 {
			t.Errorf("%q: sent %q, output %q, want nothing sent", url, sent, out)
		}
	}
	for url, host := range map[string]string{
		"https://forge.invalid":           "forge.invalid:443",
		"https://forge.invalid:8443/a@b/": "forge.invalid:8443",
		"https://[fd00::1]:3000":          "[fd00::1]:3000",
	} {
		if sent, out := send(url); len(sent) != 1 || sent[0] != "CONNECT "+host {
			t.Errorf("%q: sent %q, output %q, want [%q]", url, sent, out, "CONNECT "+host)
		}
	}
}

// TestForgejoAPIComparesWholeIPv6Hosts gives forgejo-api.sh IPv6 addresses: an
// origin whose host differs only after the first colon is refused, and the
// same host is reached however origin spells it.
func TestForgejoAPIComparesWholeIPv6Hosts(t *testing.T) {
	var got []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.Host)
	}))
	defer proxy.Close()

	for origin, same := range map[string]bool{
		"https://[fd00::1]:3000/me/demo.git":     true,
		"ssh://git@[fd00::1]:2222/me/demo.git":   true,
		"git@[fd00::1]:me/demo.git":              true,
		"https://[fd00::2]:3000/me/demo.git":     false,
		"ssh://git@[fd00::1:2]:2222/me/demo.git": false,
		"git@[fd00::2]:me/demo.git":              false,
	} {
		home, repo, git := forgejoAPIDirs(t, "https://[fd00::1]:3000")
		git("remote", "add", "origin", origin)
		cmd := forgejoAPI(t, home, repo, "GET", "/api/v1/version")
		cmd.Env = append(cmd.Env, "https_proxy="+proxy.URL, "no_proxy=", "NO_PROXY=")
		got = nil
		// The proxy opens no tunnel, so curl fails even when it may send.
		out, _ := cmd.CombinedOutput()
		if sent := len(got) != 0; sent != same {
			t.Errorf("origin %q: sent %q, output %q, want sent %v", origin, got, out, same)
		}
	}
}

// TestForgejoAPITriesAgainOnlyWhatPasses answers forgejo-api.sh as Forgejo does for about a second
// after a push, and while it works out whether a pull request fits. Those calls are sent again,
// whole, for a short while. Every other refusal is final.
func TestForgejoAPITriesAgainOnlyWhatPasses(t *testing.T) {
	const later, refused = `{"message":"Please try again later"}`, `{"message":"Does not have enough approvals"}`
	for name, c := range map[string]struct {
		method, path string
		code         int
		answer       string
		failures     int // how often the server fails before it says yes
		sent         int
	}{
		"a pull request right after the push": {"POST", "/pulls", 404, `{}`, 2, 3},
		"a merge that is being checked":       {"POST", "/pulls/7/merge", 405, later, 2, 3},
		"a merge that stays being checked":    {"POST", "/pulls/7/merge", 405, later, 99, 10},
		"a merge that is refused":             {"POST", "/pulls/7/merge", 405, refused, 99, 1},
		"a merge of a head that moved":        {"POST", "/pulls/7/merge", 409, later, 99, 1},
		"a branch without a pull request":     {"GET", "/pulls/next/fix", 404, `{}`, 99, 1},
	} {
		t.Run(name, func(t *testing.T) {
			const body = `{"Do": "squash"}`
			sent := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sent++
				if got, _ := io.ReadAll(r.Body); c.method == "POST" && string(got) != body {
					t.Errorf("call %d sent %q, want %q", sent, got, body)
				}
				if sent <= c.failures {
					w.WriteHeader(c.code)
					io.WriteString(w, c.answer)
					return
				}
				io.WriteString(w, "done")
			}))
			defer server.Close()
			home, repo, git := forgejoAPIDirs(t, server.URL)
			git("remote", "add", "origin", server.URL+"/me/demo.git")
			// A sleep that takes no time.
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "sleep"), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := forgejoAPI(t, home, repo, c.method, c.path)
			cmd.Env = append(cmd.Env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			cmd.Stdin = strings.NewReader(body)
			out, err := cmd.CombinedOutput()
			if sent != c.sent {
				t.Errorf("sent %d times, want %d", sent, c.sent)
			}
			if c.failures < c.sent {
				if err != nil || string(out) != "done" {
					t.Errorf("%v\n%s", err, out)
				}
			} else if want := "returned error: " + strconv.Itoa(c.code); err == nil || !strings.Contains(string(out), want) || strings.Contains(string(out), "message") {
				t.Errorf("%v, want only %q\n%s", err, want, out)
			}
		})
	}
}
