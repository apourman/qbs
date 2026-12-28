package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	overviewcli "github.com/apourman/qbs/qbs/overview/presentation"
)

const (
	forgejoToken = "s3cret-token"
	// ghStandIn answers like gh. Each repository is a bare one in $FAKE_GITHUB,
	// with a file called public in it when it is not private. Whoever signs in waits for
	// the file answer: empty for a yes, or why not.
	ghStandIn = `#!/bin/sh
at=$FAKE_GITHUB
if [ -f "$at/fail" ]; then
  case "$*" in *"$(cat "$at/fail")"*) echo "gh: no (HTTP 403)" >&2; exit 1 ;; esac
fi
case "$1 $2" in
"api user")
  echo $$ >>"$at/waiting"
  while [ -f "$at/slow" ]; do sleep 0.02; done
  [ ! -f "$at/signed-out" ] || { echo "To get started with GitHub CLI, please run:  gh auth login" >&2; exit 4; }
  [ ! -f "$at/expired" ] || { echo "gh: Bad credentials (HTTP 401)" >&2; exit 1; }
  [ ! -f "$at/offline" ] || { echo "error connecting to api.github.com" >&2; exit 1; }
  echo octo ;;
"auth login")
  [ "$*" = "auth login --hostname github.com --web --scopes workflow" ] || { echo "unexpected: gh $*" >&2; exit 1; }
  rm -f "$at/answer"
  echo $$ >>"$at/waiting"
  while [ -f "$at/slow-code" ]; do sleep 0.02; done
  printf '\n! First copy your one-time code: 4F7C-21AB\nOpen this URL to continue in your web browser: https://github.com/login/device\n' >&2
  until [ -f "$at/answer" ]; do sleep 0.02; done
  [ ! -s "$at/answer" ] || { cat "$at/answer" >&2; exit 1; }
  rm -f "$at/signed-out" "$at/expired" ;;
"repo view")
  [ -d "$at/$3" ] || { echo "GraphQL: Could not resolve to a Repository with the name '$3'. (repository)" >&2; exit 1; }
  private=true empty=true
  [ -f "$at/$3/public" ] && private=false
  git -C "$at/$3" rev-parse -q --verify main >/dev/null && empty=false
  echo "{\"isPrivate\":$private,\"isEmpty\":$empty}" ;;
"repo create")
  case "$*" in *--private*) ;; *) echo "not private" >&2; exit 1 ;; esac
  git init -q --bare "$at/$3" ;;
"api repos/"*/keys)
  name=${2#repos/} name=${name%/keys}
  case "$*" in
  *key=*) for a in "$@"; do case $a in key=*) echo "${a#key=}" >>"$at/$name/keys" ;; esac; done ;;
  *) [ ! -f "$at/$name/keys" ] || cut -d' ' -f1,2 "$at/$name/keys" ;;
  esac ;;
"api repos/"*/commits/*)
  name=${2#repos/} branch=${name##*/} name=${name%/commits/*}
  git -C "$at/$name" rev-parse -q --verify "$branch" || { echo "gh: Git Repository is empty. (HTTP 409)" >&2; exit 1; } ;;
*) echo "unexpected: gh $*" >&2; exit 1 ;;
esac
`
)

// computer is a home directory with projects and a notes vault, a Forgejo that
// takes real pushes, and a GitHub that only the Forgejo writes to.
type computer struct {
	t                   *testing.T
	home, forge, github string
	page                http.Handler
	url                 string
	fail                map[string]int    // "METHOD /path" prefix to the status it gets
	mirrors             map[string]string // repository to the address it is copied to
	refused             int               // how often GitHub still refuses a copy
	version             string            // what the Forgejo says it is, or "" to hide it
	asked               []string
}

func newComputer(t *testing.T) *computer {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &computer{t: t, home: home, forge: filepath.Join(home, "forge"), github: filepath.Join(home, "github"), fail: map[string]int{}, mirrors: map[string]string{}, version: "17.0.2+gitea-1.22.0"}
	for _, dir := range []string{"repos", "vault", "forge", "github", "bin", ".config/qbs"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(c)
	t.Cleanup(server.Close)
	c.url = server.URL
	for name, content := range map[string]string{
		"bin/gh":                    ghStandIn,
		".config/qbs/forgejo-token": forgejoToken + "\n",
		".gitconfig":                "[user]\n\tname = me\n\temail = me@example.com\n[forgejo]\n\turl = " + server.URL + "\n",
	} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	wait, usual := beforeLookingAgain, usualForgejo
	beforeLookingAgain, usualForgejo = 0, server.URL
	t.Cleanup(func() { beforeLookingAgain, usualForgejo = wait, usual })
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("FAKE_GITHUB", c.github)
	t.Setenv("PATH", filepath.Join(home, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	c.page = overviewcli.Handler(commands().Overview.Open(filepath.Join(home, "repos")))
	return c
}

func (c *computer) path(parts ...string) string {
	return filepath.Join(append([]string{c.home}, parts...)...)
}

// ServeHTTP is the Forgejo.
func (c *computer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.asked = append(c.asked, r.Method+" "+r.URL.Path)
	for prefix, status := range c.fail {
		if strings.HasPrefix(r.Method+" "+r.URL.Path, prefix) {
			http.Error(w, `{"message":"no: `+r.Header.Get("Authorization")+`"}`, status)
			return
		}
	}
	if r.URL.Path == "/api/forgejo/v1/version" && c.version != "" {
		if r.Header.Get("Authorization") != "" {
			c.t.Error("the token was sent to whatever answers there")
		}
		fmt.Fprintf(w, `{"version":%q}`, c.version)
		return
	}
	name, git := strings.CutPrefix(r.URL.Path, "/api/v1/repos/me/")
	if !git && !strings.HasPrefix(r.URL.Path, "/api/") {
		if _, password, _ := r.BasicAuth(); password != forgejoToken {
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		program, _ := exec.LookPath("git")
		(&cgi.Handler{Path: program, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + c.forge, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=me"}}).ServeHTTP(w, r)
		return
	}
	if r.Header.Get("Authorization") != "token "+forgejoToken {
		http.Error(w, `{"message":"bad token"}`, http.StatusUnauthorized)
		return
	}
	var body struct {
		Name, Remote_address string
		Private, Use_ssh     bool
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	repository := func(name string) {
		bare := filepath.Join(c.forge, "me", name+".git")
		if _, err := os.Stat(bare); err != nil {
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
			return
		}
		empty := exec.Command("git", "-C", bare, "rev-parse", "-q", "--verify", "main").Run() != nil
		fmt.Fprintf(w, `{"full_name":"me/%s","private":true,"empty":%v,"ssh_url":"ssh://git@localhost:2222/me/%[1]s.git"}`, name, empty)
	}
	mirror := func(address string) string {
		problem := ""
		if c.refused > 0 {
			problem = "push failed: exit status 128 - Warning: Permanently added 'github.com' (RSA) to the list of known hosts.\r\ngit@github.com: Permission denied (publickey).\r\nfatal: Could not read"
		}
		// The real one writes git@github.com:a/b.git like this.
		address = "ssh://" + strings.Replace(strings.TrimPrefix(address, "git@"), ":", "/", 1)
		return fmt.Sprintf(`{"remote_name":"copy","remote_address":%q,"public_key":"ssh-ed25519 KEY","last_error":%q}`, address, problem)
	}
	name, rest, _ := strings.Cut(name, "/")
	switch r.Method + " " + rest {
	case "GET ":
		repository(name)
	case "POST ":
	case "GET push_mirrors":
		if at := c.mirrors[name]; at != "" {
			fmt.Fprintf(w, "[%s]", mirror(at))
			return
		}
		fmt.Fprint(w, "[]")
	case "DELETE push_mirrors/copy":
		delete(c.mirrors, name)
		w.WriteHeader(http.StatusNoContent)
	case "POST push_mirrors":
		if !body.Use_ssh {
			http.Error(w, `{"message":"needs a password"}`, http.StatusBadRequest)
			return
		}
		c.mirrors[name] = body.Remote_address
		fmt.Fprint(w, mirror(body.Remote_address))
	case "POST push_mirrors-sync":
		// It answers once it has pushed, and with this when it could not.
		if c.refused > 0 {
			c.refused--
			http.Error(w, `{"message":"","url":"http://localhost/api/swagger"}`, http.StatusInternalServerError)
			return
		}
		copied := filepath.Join(c.github, strings.TrimSuffix(strings.TrimPrefix(c.mirrors[name], "git@github.com:"), ".git"))
		if keys, _ := os.ReadFile(filepath.Join(copied, "keys")); strings.Contains(string(keys), "KEY") {
			runGit(c.t, filepath.Join(c.forge, "me", name+".git"), "push", "-q", "--mirror", copied)
		}
	default:
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/user":
			fmt.Fprint(w, `{"login":"me"}`)
		case "POST /api/v1/user/repos":
			if !body.Private {
				http.Error(w, `{"message":"not private"}`, http.StatusTeapot)
				return
			}
			runGit(c.t, c.home, "init", "-q", "--bare", "-b", "main", filepath.Join(c.forge, "me", body.Name+".git"))
			w.WriteHeader(http.StatusCreated)
			repository(body.Name)
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusTeapot)
		}
	}
}

// create asks for a project and returns each finished step as "name state", and
// then what the last line says.
func (c *computer) create(body string) (steps []string, last map[string]string) {
	c.t.Helper()
	rec := request(c.page, "POST", "http://localhost/api/projects", body)
	if rec.Code != http.StatusOK {
		c.t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), forgejoToken) {
		c.t.Errorf("the page was sent the token: %s", rec.Body)
	}
	for _, line := range strings.Split(strings.TrimSpace(rec.Body.String()), "\n") {
		last = map[string]string{}
		if err := json.Unmarshal([]byte(line), &last); err != nil {
			c.t.Fatalf("%v in %s", err, line)
		}
		if last["step"] != "" && last["state"] != "doing" {
			steps = append(steps, last["step"]+" "+last["state"])
		}
	}
	return steps, last
}

func gitSays(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(runGit(t, dir, args...))
}

func (c *computer) read(parts ...string) string {
	c.t.Helper()
	data, err := os.ReadFile(c.path(parts...))
	if err != nil {
		c.t.Error(err)
	}
	return string(data)
}

const (
	recipeBox = `{"name":" Recipe  box","about":"Keeps our recipes.\n","builtWith":"Go","first":["Add a recipe: paste a link"," ","Make a list"],"forgejo":true,"github":true,"saveOnline":true}`
	allDone   = "home done, code done, forgejo done, github done, work done"
)

func TestNewProjectSetsUpEverything(t *testing.T) {
	c := newComputer(t)
	steps, last := c.create(recipeBox)
	if got := strings.Join(steps, ", "); got != allDone || last["project"] != "recipe-box" {
		t.Fatalf("got %s, then %v", got, last)
	}

	code := c.path("repos", "recipe-box")
	if got := gitSays(t, code, "log", "--format=%s", "--name-only"); got != "chore: start the project\n\nREADME.md" {
		t.Errorf("first commit = %q", got)
	}
	if got := c.read("repos", "recipe-box", "README.md"); got != "# Recipe box\n\nKeeps our recipes.\n" {
		t.Errorf("README = %q", got)
	}
	if got := gitSays(t, code, "status", "--porcelain"); got != "" {
		t.Errorf("Git sees what it should ignore: %s", got)
	}
	card := c.read("vault", "recipe-box", "project.md")
	for _, want := range []string{"name: \"Recipe box\"\n", "code: \"~/repos/recipe-box\"\n", "save-online: true\n"} {
		if !strings.Contains(card, want) {
			t.Errorf("no %q in the card:\n%s", want, card)
		}
	}
	for _, folder := range []string{"backlog", "specs", "research", "artifacts"} {
		if to, _ := os.Readlink(filepath.Join(code, "."+folder)); to != c.path("vault", "recipe-box", folder) {
			t.Errorf(".%s leads to %q", folder, to)
		}
	}
	if _, err := os.Stat(filepath.Join(code, "docs", "agents", "backlog.md")); err != nil {
		t.Error("qbs init did not run:", err)
	}

	head := gitSays(t, code, "rev-parse", "HEAD")
	for _, at := range []string{c.path("forge", "me", "recipe-box.git"), c.path("github", "octo", "recipe-box")} {
		if got := gitSays(t, at, "rev-parse", "main", "next"); got != head+"\n"+head {
			t.Errorf("%s has %s, want %s twice", at, got, head)
		}
	}
	config := c.read("repos", "recipe-box", ".git", "config")
	for _, want := range []string{"ssh://git@localhost:2222/me/recipe-box.git", "https://github.com/octo/recipe-box.git", "merge = refs/heads/main"} {
		if !strings.Contains(config, want) {
			t.Errorf("no %s in\n%s", want, config)
		}
	}
	if strings.Contains(config, forgejoToken) || strings.Contains(config, c.url) {
		t.Errorf("the push address or token was kept:\n%s", config)
	}

	overview := request(c.page, "GET", "http://localhost/api/overview", "").Body.String()
	for _, want := range []string{
		`"about":"Keeps our recipes."`, `"onlyHere":false`, `"notesDir":"~/vault/recipe-box"`,
		`"title":"Set up the code structure and checks"`, `"title":"Add a recipe: paste a link"`, `"title":"Make a list"`,
	} {
		if !strings.Contains(overview, want) {
			t.Errorf("no %s in %s", want, overview)
		}
	}
	if n := strings.Count(overview, `"waitsOn":"001"`); n != 2 {
		t.Errorf("%d items wait for 001, want 2: %s", n, overview)
	}
	setup := request(c.page, "GET", "http://localhost/api/items/recipe-box/001-set-up-the-code-structure-and-checks", "").Body.String()
	for _, want := range []string{"Keeps our recipes.", "Go", "project-structure"} {
		if !strings.Contains(setup, want) {
			t.Errorf("item 001 does not say %q: %s", want, setup)
		}
	}
}

func TestNewProjectDoesOnlyWhatIsSwitchedOn(t *testing.T) {
	c := newComputer(t)
	steps, _ := c.create(`{"name":"plain","about":"A thing."}`)
	if got := strings.Join(steps, ", "); got != "home done, code done, work done" {
		t.Errorf("got %s", got)
	}
	if len(c.asked) > 0 {
		t.Errorf("Forgejo was asked %v", c.asked)
	}
	if card := c.read("vault", "plain", "project.md"); !strings.Contains(card, "save-online: false") {
		t.Errorf("the card lets its notes be saved online:\n%s", card)
	}
	steps, _ = c.create(`{"name":"no copy","about":"A thing.","forgejo":true}`)
	if got := strings.Join(steps, ", "); got != "home done, code done, forgejo done, work done" {
		t.Errorf("got %s", got)
	}
	if got := gitSays(t, c.path("repos", "no-copy"), "config", "forgejo.mirror"); got != "no" {
		t.Errorf("forgejo.mirror = %q, so ship-staged would offer a copy", got)
	}
	if err := os.RemoveAll(c.path("vault")); err != nil {
		t.Fatal(err)
	}
	c.create(`{"name":"no vault","about":"A thing."}`)
	if to, err := os.Readlink(c.path("repos", "no-vault", ".backlog")); to != c.path("qbs-notes", "no-vault", "backlog") {
		t.Errorf("without a vault the notes are in %q: %v", to, err)
	}
}

func TestNewProjectSendsNoTokenToAProxy(t *testing.T) {
	c := newComputer(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the proxy was sent %s %s", r.Method, r.URL)
		http.Error(w, "no", http.StatusBadGateway)
	}))
	defer proxy.Close()
	t.Setenv("http_proxy", proxy.URL)
	t.Setenv("no_proxy", "")
	if steps, _ := c.create(`{"name":"box","about":"A box.","forgejo":true}`); strings.Join(steps, ", ") != "home done, code done, forgejo done, work done" {
		t.Errorf("got %v", steps)
	}
}

func TestNewProjectRefusesANameInUse(t *testing.T) {
	c := newComputer(t)
	for _, dir := range []string{"repos/Socorro", "repos/other/.git", "vault/only-notes/specs/x", "vault/loose"} {
		if err := os.MkdirAll(c.path(dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(c.path("vault", "Capitals"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, note := range []string{"only-notes/specs/x/spec.md", "loose/idea.md", "Capitals/idea.md"} {
		if err := os.WriteFile(c.path("vault", note), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"socorro", "Other", "Only notes", "Loose", "capitals", "", " ?! ", "レシピ"} {
		body, _ := json.Marshal(map[string]any{"name": name, "about": "A thing.", "forgejo": true})
		if steps, last := c.create(string(body)); len(steps) > 0 || last["refusal"] == "" {
			t.Errorf("%q: %v %v", name, steps, last)
		}
	}
	if _, last := c.create(`{"name":"fine"}`); last["refusal"] == "" {
		t.Error("a project with no description was made")
	}
	entries, _ := os.ReadDir(c.path("repos"))
	if len(entries) != 2 || len(c.asked) > 0 {
		t.Errorf("something was made: %v %v", entries, c.asked)
	}
}

func TestNewProjectCanBeTriedAgain(t *testing.T) {
	for at, done := range map[string]string{
		"GET /api/v1/repos/me/recipe-box":               "home done, code done, forgejo failed",
		"POST /api/v1/user/repos":                       "home done, code done, forgejo failed",
		"POST /me/recipe-box.git":                       "home done, code done, forgejo failed",
		"POST /api/v1/repos/me/recipe-box/push_mirrors": "home done, code done, forgejo done, github failed",
	} {
		t.Run(at, func(t *testing.T) {
			c := newComputer(t)
			c.fail[at] = http.StatusForbidden
			if steps, last := c.create(recipeBox); strings.Join(steps, ", ") != done || last["text"] == "" {
				t.Fatalf("got %v, then %v", steps, last)
			}
			delete(c.fail, at)
			// A second try, and a third with nothing left to do.
			for range 2 {
				if steps, last := c.create(recipeBox); strings.Join(steps, ", ") != allDone {
					t.Fatalf("got %v, then %v", steps, last)
				}
			}
			if items, _ := os.ReadDir(c.path("vault", "recipe-box", "backlog", "items")); len(items) != 3 {
				t.Errorf("%d items, want 3", len(items))
			}
			if keys := strings.Count(c.read("github", "octo", "recipe-box", "keys"), "KEY"); keys != 1 {
				t.Errorf("GitHub has %d keys, want 1", keys)
			}
		})
	}
}

func TestNewProjectCanBeTriedAgainAfterGitHubFails(t *testing.T) {
	for _, at := range []string{"repo create", "key="} {
		t.Run(at, func(t *testing.T) {
			c := newComputer(t)
			fail := c.path("github", "fail")
			if err := os.WriteFile(fail, []byte(at), 0o644); err != nil {
				t.Fatal(err)
			}
			if steps, last := c.create(recipeBox); steps[len(steps)-1] != "github failed" {
				t.Fatalf("got %v, then %v", steps, last)
			}
			if err := os.Remove(fail); err != nil {
				t.Fatal(err)
			}
			if steps, last := c.create(recipeBox); strings.Join(steps, ", ") != allDone {
				t.Errorf("got %v, then %v", steps, last)
			}
		})
	}
}

func TestNewProjectDropsACopySwitchedOffAfterAFailure(t *testing.T) {
	c := newComputer(t)
	c.refused = 1000
	if steps, last := c.create(recipeBox); steps[len(steps)-1] != "github failed" || c.mirrors["recipe-box"] == "" {
		t.Fatalf("got %v, then %v", steps, last)
	}
	body := strings.Replace(recipeBox, `"github":true`, `"github":false`, 1)
	if steps, last := c.create(body); steps[len(steps)-1] != "work done" || c.mirrors["recipe-box"] != "" {
		t.Errorf("got %v, then %v; still copied to %q", steps, last, c.mirrors["recipe-box"])
	}
}

func TestNewProjectLinksAFolderThatWasOnlyStarted(t *testing.T) {
	c := newComputer(t)
	dir := c.path("repos", "recipe-box")
	runGit(t, c.home, "init", "-q", "-b", "main", dir)
	runGit(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: start the project")
	if err := os.MkdirAll(filepath.Join(dir, ".backlog", "items"), 0o755); err != nil {
		t.Fatal(err)
	}
	if steps, last := c.create(recipeBox); strings.Join(steps, ", ") != allDone {
		t.Fatalf("got %v, then %v", steps, last)
	}
	if items, _ := os.ReadDir(c.path("vault", "recipe-box", "backlog", "items")); len(items) != 3 {
		t.Errorf("%d items in the vault, want 3", len(items))
	}
}

func TestNewProjectWaitsForGitHubToTakeTheKey(t *testing.T) {
	c := newComputer(t)
	c.refused = 2
	if steps, last := c.create(recipeBox); strings.Join(steps, ", ") != allDone {
		t.Errorf("got %v, then %v", steps, last)
	}
	c = newComputer(t)
	c.refused = 1000
	if steps, last := c.create(recipeBox); steps[len(steps)-1] != "github failed" || !strings.HasSuffix(last["text"], "to GitHub: git@github.com: Permission denied (publickey).") {
		t.Errorf("got %v, then %v", steps, last)
	}
}

func TestNewProjectLeavesOtherRepositoriesAlone(t *testing.T) {
	c := newComputer(t)
	work := c.path("work")
	runGit(t, c.home, "init", "-q", "-b", "main", work)
	runGit(t, work, "commit", "-q", "--allow-empty", "-m", "mine")
	for _, at := range []string{c.path("forge", "me", "on-forge.git"), c.path("github", "octo", "on-github"), c.path("github", "octo", "public")} {
		runGit(t, c.home, "init", "-q", "--bare", "-b", "main", at)
	}
	runGit(t, work, "push", "-q", c.path("forge", "me", "on-forge.git"), "main")
	runGit(t, work, "push", "-q", c.path("github", "octo", "on-github"), "main")
	if err := os.WriteFile(c.path("github", "octo", "public", "public"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"on forge": "forgejo failed", "on github": "github failed", "public": "github failed"} {
		steps, last := c.create(fmt.Sprintf(`{"name":%q,"about":"A thing.","forgejo":true,"github":true}`, name))
		if steps[len(steps)-1] != want || !strings.Contains(last["text"], "already") {
			t.Errorf("%s: %v, then %v", name, steps, last)
		}
	}
	for _, at := range []string{c.path("forge", "me", "on-forge.git"), c.path("github", "octo", "on-github")} {
		if got := gitSays(t, at, "log", "--all", "--format=%s"); got != "mine" {
			t.Errorf("%s now holds %q", at, got)
		}
	}
}

func TestNewProjectAnswersOnlyThisPage(t *testing.T) {
	c := newComputer(t)
	for name, ask := range map[string]func(*http.Request){
		"another host": func(r *http.Request) { r.Host = "evil.example" },
		"a plain form": func(r *http.Request) { r.Header.Set("content-type", "text/plain") },
	} {
		req := httptest.NewRequest("POST", "http://localhost/api/projects", strings.NewReader(recipeBox))
		req.Header.Set("content-type", "application/json")
		ask(req)
		rec := httptest.NewRecorder()
		c.page.ServeHTTP(rec, req)
		if rec.Code < 400 {
			t.Errorf("%s = %d %s", name, rec.Code, rec.Body)
		}
	}
	if entries, _ := os.ReadDir(c.path("repos")); len(entries) > 0 {
		t.Errorf("made %v", entries)
	}
	if got := request(c.page, "GET", "http://localhost/", "").Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("another website may show the page inside its own: X-Frame-Options %q", got)
	}
	// The token goes only to this computer, or over https.
	runGit(t, c.home, "config", "--global", "forgejo.url", "http://forge.example")
	if setup := request(c.page, "GET", "http://localhost/api/setup", "").Body.String(); !strings.Contains(setup, `"forgejo":{"account":"","problem":"`) || strings.Contains(setup, `"forgejo":{"account":"","problem":""`) {
		t.Errorf("setup = %s", setup)
	}
}
