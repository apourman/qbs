package qbs

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestForgejoAPICreatesRepoBeforeOrigin runs ship-staged's forgejo-api.sh the
// way new-project does: in a fresh repository with no origin, it sends an
// absolute API path to forgejo.url with the token. Once origin names another
// host, the same call is refused before the token leaves.
func TestForgejoAPICreatesRepoBeforeOrigin(t *testing.T) {
	script, err := filepath.Abs(".agents/skills/ship-staged/forgejo-api.sh")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		io.WriteString(w, `{"ssh_url": "ssh://git@127.0.0.1:2222/me/demo.git"}`)
	}))
	defer server.Close()

	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config/qbs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config/qbs/forgejo-token"), []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	git := func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "forgejo.url", server.URL)
	call := func() (string, error) {
		cmd := exec.Command("sh", script, "POST", "/api/v1/user/repos")
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "HOME="+home)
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

// TestForgejoAPIReachesLocalhostAt127 gives forgejo-api.sh a localhost address
// while a proxy is set and another server holds the same port on ::1. The call
// must reach the server at 127.0.0.1, and only that one.
func TestForgejoAPIReachesLocalhostAt127(t *testing.T) {
	script, err := filepath.Abs(".agents/skills/ship-staged/forgejo-api.sh")
	if err != nil {
		t.Fatal(err)
	}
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
		other := &httptest.Server{Listener: listener, Config: &http.Server{Handler: record("::1")}}
		other.Start()
		defer other.Close()
	} else {
		t.Logf("not listening on ::1: %v", err)
	}

	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config/qbs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config/qbs/forgejo-token"), []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "forgejo.url", "http://localhost:" + port}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	cmd := exec.Command("sh", script, "GET", "/api/v1/version")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "HOME="+home, "http_proxy="+proxy.URL, "no_proxy=", "NO_PROXY=")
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
