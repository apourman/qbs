package qbs

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
