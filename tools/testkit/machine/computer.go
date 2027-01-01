// Package machine is a computer for tests to run qbs on: folders of projects, stand-in
// programs, and a Forgejo and a GitHub that take real pushes. It also holds what the
// tests in cli/tests/cmd/qbs share with those that stay in package main.
package machine

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	// ForgejoToken is the token the computer has saved.
	ForgejoToken = "s3cret-token"
	// GitHubToken is what its GitHub lets in.
	GitHubToken = "gho_s3cret"
	// ghStandIn answers like gh. Each repository is a bare one in $FAKE_GITHUB,
	// with a file called public in it when it is not private. Whoever signs in waits for
	// the file answer: empty for a yes, or why not. The file asked has what it was asked.
	ghStandIn = `#!/bin/sh
at=$FAKE_GITHUB
echo "$*" >>"$at/asked"
if [ -f "$at/fail" ]; then
  case "$*" in *"$(cat "$at/fail")"*) echo "gh: no (HTTP 403)" >&2; exit 1 ;; esac
fi
case "$1 $2" in
"api user")
  echo ${QBS_TEST_PID:-$$} >>"$at/waiting"
  while [ -f "$at/slow" ]; do sleep 0.02; done
  [ ! -f "$at/signed-out" ] || { echo "To get started with GitHub CLI, please run:  gh auth login" >&2; exit 4; }
  [ ! -f "$at/expired" ] || { echo "gh: Bad credentials (HTTP 401)" >&2; exit 1; }
  [ ! -f "$at/offline" ] || { echo "error connecting to api.github.com" >&2; exit 1; }
  echo octo ;;
"auth login")
  [ "$*" = "auth login --hostname github.com --web --scopes workflow" ] || { echo "unexpected: gh $*" >&2; exit 1; }
  rm -f "$at/answer"
  echo ${QBS_TEST_PID:-$$} >>"$at/waiting"
  while [ -f "$at/slow-code" ]; do sleep 0.02; done
  printf '\n! First copy your one-time code: 4F7C-21AB\nOpen this URL to continue in your web browser: https://github.com/login/device\n' >&2
  until [ -f "$at/answer" ]; do sleep 0.02; done
  [ ! -s "$at/answer" ] || { cat "$at/answer" >&2; exit 1; }
  rm -f "$at/signed-out" "$at/expired" ;;
"repo view")
  [ ! -f "$at/offline" ] || { echo "error connecting to api.github.com" >&2; exit 1; }
  [ -d "$at/$3" ] || [ ! -f "$at/$3.renamed" ] || { echo '{"nameWithOwner":"octo/another","isPrivate":true,"isEmpty":true}'; exit; }
  [ -d "$at/$3" ] || { echo "GraphQL: Could not resolve to a Repository with the name '$3'. (repository)" >&2; exit 1; }
  private=true empty=true
  [ -f "$at/$3/public" ] && private=false
  git -C "$at/$3" rev-parse -q --verify main >/dev/null && empty=false
  echo "{\"nameWithOwner\":\"$3\",\"isPrivate\":$private,\"isEmpty\":$empty}" ;;
"repo list")
  [ ! -f "$at/offline" ] || { echo "error connecting to api.github.com" >&2; exit 1; }
  list=
  for one in "$at/$3"/*/; do
    [ -f "$one/HEAD" ] || continue
    empty=false private=true
    [ -n "$(git -C "$one" for-each-ref refs/heads)" ] || empty=true
    [ ! -f "$one/public" ] || private=false
    list="$list,{\"nameWithOwner\":\"$3/$(basename "$one")\",\"isPrivate\":$private,\"isEmpty\":$empty}"
  done
  echo "[${list#,}]" ;;
"repo create")
  case "$*" in *--private*) ;; *) echo "not private" >&2; exit 1 ;; esac
  [ ${#6} -le 360 ] || { echo "GraphQL: Description cannot be more than 350 characters (createRepository)" >&2; exit 1; }
  git init -q --bare "$at/$3" ;;
"auth git-credential")
  [ "$3" != get ] || printf 'username=octo\npassword=gho_s3cret\n' ;;
"api repos/"*/keys)
  name=${2#repos/} name=${name%/keys}
  case "$*" in
  *key=*) for a in "$@"; do case $a in key=*) echo "${a#key=}" >>"$at/$name/keys" ;; esac; done ;;
  *) [ ! -f "$at/$name/keys" ] || cut -d' ' -f1,2 "$at/$name/keys" ;;
  esac ;;
"api repos/"*/branches)
  name=${2#repos/} name=${name%/branches}
  git -C "$at/$name" for-each-ref --format='%(refname:lstrip=2) %(objectname)' refs/heads ;;
"api repos/"*/tags)
  name=${2#repos/} name=${name%/tags}
  git -C "$at/$name" for-each-ref --format='%(refname:lstrip=2) %(objectname)' refs/tags ;;
"api repos/"*/commits/*)
  name=${2#repos/} branch=${name##*/} name=${name%/commits/*}
  git -C "$at/$name" rev-parse -q --verify "$branch" || { echo "gh: Git Repository is empty. (HTTP 409)" >&2; exit 1; } ;;
*) echo "unexpected: gh $*" >&2; exit 1 ;;
esac
`
)

const (
	// RecipeBox asks for a project with a copy on GitHub.
	RecipeBox = `{"name":" Recipe  box","about":"Keeps our recipes.\n","builtWith":"Go","first":["Add a recipe: paste a link"," ","Make a list"],"code":"server","copy":true,"saveOnline":true}`
	// AllDone is every step of RecipeBox, finished.
	AllDone = "home done, code done, memories done, forgejo done, github done, work done"
)

// Computer is a home directory with projects and a notes vault, and a Forgejo and a
// GitHub that take real pushes.
type Computer struct {
	T                   *testing.T
	Home, Forge, GitHub string
	Page                http.Handler
	URL                 string
	Fail                map[string]int    // "METHOD /path" prefix to the status it gets
	Mirrors             map[string]string // repository to the address it is copied to
	Refused             int               // how often GitHub still refuses a copy
	Version             string            // what the Forgejo says it is, or "" to hide it
	Offline             bool              // whether Git cannot reach GitHub
	Asked               []string
	// Signed counts the requests that the Forgejo got with a key or a password.
	Signed atomic.Int32
	// NoLarge says that the Forgejo takes no large files, as one without LFS_START_SERVER.
	NoLarge bool
	// Elsewhere is where the Forgejo says that large files go to and come from.
	Elsewhere string
	// OnLarge is called when a large file begins to come, or is nil.
	OnLarge func()
}

// Sum is the SHA-256 of text, and so what Git LFS calls a large file with it.
func Sum(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

// Pointer is what Git LFS has in the history for a large file with text.
func Pointer(text string) string {
	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", Sum(text), len(text))
}

// Large is where the Forgejo keeps the large files of the user's repository called name, each
// named for its SHA-256.
func (c *Computer) Large(name string) string { return filepath.Join(c.Forge, "large", name) }

// large answers what Git LFS asks about the files of the repository called name.
func (c *Computer) large(w http.ResponseWriter, r *http.Request, name, what string) {
	const kind = "application/vnd.git-lfs+json"
	w.Header().Set("Content-Type", kind)
	switch oid, size, _ := strings.Cut(strings.TrimPrefix(what, "objects/"), "/"); {
	case c.NoLarge:
		http.NotFound(w, r)
	case r.Method == "POST" && what == "objects/batch" && r.Header.Get("Accept") == kind:
		type object struct {
			OID     string         `json:"oid"`
			Size    int64          `json:"size"`
			Actions map[string]any `json:"actions,omitempty"`
			Error   map[string]any `json:"error,omitempty"`
		}
		var body struct {
			Operation string
			Objects   []object
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			c.T.Error(err)
		}
		for i, one := range body.Objects {
			info, err := os.Stat(filepath.Join(c.Large(name), one.OID))
			has := err == nil && info.Size() == one.Size
			link := map[string]any{"href": c.Elsewhere + "/" + one.OID, "header": map[string]string{"Authorization": r.Header.Get("Authorization")}}
			switch {
			case body.Operation == "upload" && !has:
				body.Objects[i].Actions = map[string]any{"upload": link, "verify": link}
			case body.Operation == "download" && has:
				body.Objects[i].Actions = map[string]any{"download": link}
			case body.Operation == "download":
				body.Objects[i].Error = map[string]any{"code": 404, "message": "Not Found"}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": body.Objects})
	case r.Method == "PUT":
		if c.OnLarge != nil {
			c.OnLarge()
		}
		data, err := io.ReadAll(r.Body)
		if err != nil || Sum(string(data)) != oid || strconv.Itoa(len(data)) != size {
			http.Error(w, `{"message":"content hash does not match OID"}`, http.StatusUnprocessableEntity)
			return
		}
		if err := errors.Join(os.MkdirAll(c.Large(name), 0o755), os.WriteFile(filepath.Join(c.Large(name), oid), data, 0o644)); err != nil {
			c.T.Error(err)
		}
	default:
		http.Error(w, `{"message":"unexpected"}`, http.StatusUnsupportedMediaType)
	}
}

// New makes a computer and makes it the one of this test: HOME and the programs on
// PATH are its own. Its Forgejo is served by serve, which returns where. The caller
// sets Page.
func New(t *testing.T, serve func(forgejo http.Handler) (url string)) *Computer {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &Computer{T: t, Home: home, Forge: filepath.Join(home, "forge"), GitHub: filepath.Join(home, "github"), Fail: map[string]int{}, Mirrors: map[string]string{}, Version: "17.0.2+gitea-1.22.0"}
	for _, dir := range []string{"repos", "vault", "forge", "github", "bin", ".config/qbs"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c.URL = serve(c)
	proxy := c.serveGitHub()
	for name, content := range map[string]string{
		".config/qbs/forgejo-token": ForgejoToken + "\n",
		// qbs saves notes in a Forgejo by itself, a while after it starts. A slow test would find
		// that among what it asked for, so one about saving deletes this file.
		".config/qbs/saving.json": `{"forgejo":{"Off":true}}`,
		// Git's upkeep in the background would change a repository that a test copies.
		".gitconfig": "[user]\n\tname = me\n\temail = me@example.com\n[maintenance]\n\tauto = false\n[receive]\n\tautogc = false\n[forgejo]\n\turl = " + c.URL + "\n[http \"https://github.com/\"]\n\tproxy = " + proxy + "\n\tsslVerify = false\n",
	} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	Script(t, filepath.Join(home, "bin", "gh"), ghStandIn)
	Home(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("FAKE_GITHUB", c.GitHub)
	t.Setenv("PATH", filepath.Join(home, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	return c
}

func (c *Computer) Path(parts ...string) string {
	return filepath.Join(append([]string{c.Home}, parts...)...)
}

// serveGitHub is where Git finds github.com. It returns the proxy that leads there, so
// that qbs uses the real address and nothing reaches the real one.
func (c *Computer) serveGitHub() (proxy string) {
	github := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for prefix, status := range c.Fail {
			if strings.HasPrefix(r.Method+" "+r.URL.Path, prefix) {
				http.Error(w, "no", status)
				return
			}
		}
		if user, password, _ := r.BasicAuth(); user != "octo" || password != GitHubToken {
			w.Header().Set("WWW-Authenticate", `Basic realm="GitHub"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		r.URL.Path = strings.Replace(r.URL.Path, ".git/", "/", 1)
		program, _ := exec.LookPath("git")
		(&cgi.Handler{Path: program, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + c.GitHub, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=octo", "GIT_CONFIG_GLOBAL=" + c.Path(".gitconfig")}}).ServeHTTP(w, r)
	}))
	c.T.Cleanup(github.Close)
	return wayToGitHub(c.T, github, func() bool { return c.Offline })
}

// wayToGitHub returns the address of a proxy that leads from github.com and its API to
// github, unless offline says that it is out of reach, and to nowhere else.
func wayToGitHub(t *testing.T, github *httptest.Server, offline func() bool) string {
	way := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline() || r.Method != http.MethodConnect || r.Host != "github.com:443" && r.Host != "api.github.com:443" {
			http.Error(w, "no way to "+r.Host, http.StatusBadGateway)
			return
		}
		there, err := net.Dial("tcp", github.Listener.Addr().String())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		here, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		fmt.Fprint(here, "HTTP/1.1 200 OK\r\n\r\n")
		go func() { _, _ = io.Copy(there, here); there.Close() }()
		_, _ = io.Copy(here, there)
		here.Close()
	}))
	t.Cleanup(way.Close)
	return way.URL
}

// ServeHTTP is the Forgejo.
func (c *Computer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/healthz" { // qbs asks its own whether it is well
		return
	}
	c.Asked = append(c.Asked, r.Method+" "+r.URL.Path)
	if r.Header.Get("Authorization") != "" {
		c.Signed.Add(1)
	}
	for prefix, status := range c.Fail {
		if strings.HasPrefix(r.Method+" "+r.URL.Path, prefix) {
			http.Error(w, `{"message":"no: `+r.Header.Get("Authorization")+`"}`, status)
			return
		}
	}
	if r.URL.Path == "/api/forgejo/v1/version" && c.Version != "" {
		if r.Header.Get("Authorization") != "" {
			c.T.Error("the token was sent to whatever answers there")
		}
		fmt.Fprintf(w, `{"version":%q}`, c.Version)
		return
	}
	name, git := strings.CutPrefix(r.URL.Path, "/api/v1/repos/me/")
	if !git && !strings.HasPrefix(r.URL.Path, "/api/") {
		if _, password, _ := r.BasicAuth(); password != ForgejoToken {
			// As Forgejo does: without it Git sends no password.
			w.Header().Set("WWW-Authenticate", `Basic realm="Forgejo"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		if name, what, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/me/"), ".git/info/lfs/"); ok {
			c.large(w, r, name, what)
			return
		}
		program, _ := exec.LookPath("git")
		(&cgi.Handler{Path: program, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + c.Forge, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=me"}}).ServeHTTP(w, r)
		return
	}
	if r.Header.Get("Authorization") != "token "+ForgejoToken {
		http.Error(w, `{"message":"bad token"}`, http.StatusUnauthorized)
		return
	}
	var body struct {
		Name, Remote_address string
		Private, Use_ssh     bool
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	about := func(name string) string {
		empty := exec.Command("git", "-C", filepath.Join(c.Forge, "me", name+".git"), "rev-parse", "-q", "--verify", "main").Run() != nil
		return fmt.Sprintf(`{"full_name":"me/%s","private":true,"empty":%v,"ssh_url":"ssh://git@localhost:2222/me/%[1]s.git"}`, name, empty)
	}
	repository := func(name string) {
		if _, err := os.Stat(filepath.Join(c.Forge, "me", name+".git")); err != nil {
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
			return
		}
		fmt.Fprint(w, about(name))
	}
	mirror := func(address string) string {
		problem := ""
		if c.Refused > 0 {
			problem = "push failed: exit status 128 - Warning: Permanently added 'github.com' (RSA) to the list of known hosts.\r\ngit@github.com: Permission denied (publickey).\r\nfatal: Could not read"
		}
		// The real one writes git@github.com:a/b.git like this.
		address = "ssh://" + strings.Replace(strings.TrimPrefix(address, "git@"), ":", "/", 1)
		return fmt.Sprintf(`{"remote_name":"copy","remote_address":%q,"public_key":"ssh-ed25519 KEY","last_error":%q}`, address, problem)
	}
	name, rest, _ := strings.Cut(name, "/")
	if commit, ok := strings.CutPrefix(rest, "git/commits/"); ok && r.Method == "GET" {
		if exec.Command("git", "-C", filepath.Join(c.Forge, "me", name+".git"), "cat-file", "-e", commit+"^{commit}").Run() != nil {
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
			return
		}
		fmt.Fprintf(w, `{"sha":%q}`, commit)
		return
	}
	switch r.Method + " " + rest {
	case "GET tags":
		said, _ := exec.Command("git", "-C", filepath.Join(c.Forge, "me", name+".git"), "for-each-ref", "--format=%(refname:lstrip=2) %(objectname)", "refs/tags").Output()
		list := []string{}
		for line := range strings.Lines(string(said)) {
			tag, commit, _ := strings.Cut(strings.TrimSpace(line), " ")
			list = append(list, fmt.Sprintf(`{"name":%q,"commit":{"sha":%q}}`, tag, commit))
		}
		fmt.Fprintf(w, "[%s]", strings.Join(list, ","))
	case "GET branches":
		said, _ := exec.Command("git", "-C", filepath.Join(c.Forge, "me", name+".git"), "for-each-ref", "--format=%(refname:lstrip=2) %(objectname)", "refs/heads").Output()
		list := []string{}
		for line := range strings.Lines(string(said)) {
			branch, head, _ := strings.Cut(strings.TrimSpace(line), " ")
			list = append(list, fmt.Sprintf(`{"name":%q,"commit":{"id":%q}}`, branch, head))
		}
		fmt.Fprintf(w, "[%s]", strings.Join(list, ","))
	case "GET ":
		repository(name)
	case "POST ":
	case "GET branches/main":
		bare := filepath.Join(c.Forge, "me", name+".git")
		if head, err := exec.Command("git", "-C", bare, "rev-parse", "-q", "--verify", "main").Output(); err == nil {
			fmt.Fprintf(w, `{"name":"main","commit":{"id":%q}}`, strings.TrimSpace(string(head)))
			return
		}
		http.Error(w, `{"message":"branch does not exist"}`, http.StatusNotFound)
	case "GET push_mirrors":
		if at := c.Mirrors[name]; at != "" {
			fmt.Fprintf(w, "[%s]", mirror(at))
			return
		}
		fmt.Fprint(w, "[]")
	case "DELETE push_mirrors/copy":
		delete(c.Mirrors, name)
		w.WriteHeader(http.StatusNoContent)
	case "POST push_mirrors":
		if !body.Use_ssh {
			http.Error(w, `{"message":"needs a password"}`, http.StatusBadRequest)
			return
		}
		c.Mirrors[name] = body.Remote_address
		fmt.Fprint(w, mirror(body.Remote_address))
	case "POST push_mirrors-sync":
		// It answers once it has pushed, and with this when it could not.
		if c.Refused > 0 {
			c.Refused--
			http.Error(w, `{"message":"","url":"http://localhost/api/swagger"}`, http.StatusInternalServerError)
			return
		}
		copied := filepath.Join(c.GitHub, strings.TrimSuffix(strings.TrimPrefix(c.Mirrors[name], "git@github.com:"), ".git"))
		if keys, _ := os.ReadFile(filepath.Join(copied, "keys")); strings.Contains(string(keys), "KEY") {
			Git(c.T, filepath.Join(c.Forge, "me", name+".git"), "push", "-q", "--mirror", copied)
		}
	default:
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/user":
			fmt.Fprint(w, `{"login":"me"}`)
		case "GET /api/v1/user/repos":
			var list []string
			all, _ := os.ReadDir(filepath.Join(c.Forge, "me"))
			for _, one := range all {
				list = append(list, about(strings.TrimSuffix(one.Name(), ".git")))
			}
			fmt.Fprintf(w, "[%s]", strings.Join(list, ","))
		case "POST /api/v1/user/repos":
			if !body.Private {
				http.Error(w, `{"message":"not private"}`, http.StatusTeapot)
				return
			}
			Git(c.T, c.Home, "init", "-q", "--bare", "-b", "main", filepath.Join(c.Forge, "me", body.Name+".git"))
			w.WriteHeader(http.StatusCreated)
			repository(body.Name)
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusTeapot)
		}
	}
}

// Create asks for a project and returns each finished step as "name state", and
// then what the last line says.
func (c *Computer) Create(body string) (steps []string, last map[string]string) {
	c.T.Helper()
	rec := Request(c.Page, "POST", "http://localhost/api/projects", body)
	if rec.Code != http.StatusOK {
		c.T.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if said := rec.Body.String(); strings.Contains(said, ForgejoToken) || strings.Contains(said, GitHubToken) {
		c.T.Errorf("the page was sent the token: %s", rec.Body)
	}
	for _, line := range strings.Split(strings.TrimSpace(rec.Body.String()), "\n") {
		last = map[string]string{}
		if err := json.Unmarshal([]byte(line), &last); err != nil {
			c.T.Fatalf("%v in %s", err, line)
		}
		if last["step"] != "" && last["state"] != "doing" {
			steps = append(steps, last["step"]+" "+last["state"])
		}
	}
	return steps, last
}

func (c *Computer) Read(parts ...string) string {
	c.T.Helper()
	data, err := os.ReadFile(c.Path(parts...))
	if err != nil {
		c.T.Error(err)
	}
	return string(data)
}

// Push is a git push in dir as the user types it, with nobody there to answer.
func Push(dir string) (string, error) {
	cmd := exec.Command("git", "push")
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	said, err := cmd.CombinedOutput()
	return string(said), err
}
