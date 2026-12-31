package qbs_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

func gitSays(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(machine.Git(t, dir, args...))
}

const (
	forgejoToken = machine.ForgejoToken
	gitHubToken  = machine.GitHubToken
	recipeBox    = machine.RecipeBox
	allDone      = machine.AllDone
)

// computer is a machine.Computer whose page is the real program's.
type computer struct{ *machine.Computer }

func newComputer(t *testing.T) *computer {
	t.Helper()
	c := &computer{machine.New(t, func(forgejo http.Handler) string { return usual.serve(t, forgejo) })}
	c.Page = page(t, program, c.Path("repos"))
	return c
}

// origin is where the project called name reaches its home in Forgejo. Windows may have no SSH key
// for that, so there it is the web address, where qbs signs in with the token.
func (c *computer) origin(name string) string {
	if runtime.GOOS == "windows" {
		return c.URL + "/me/" + name + ".git"
	}
	return "ssh://git@localhost:2222/me/" + name + ".git"
}

// notes is what qbs notes says about the project called name, asked in its code folder.
func (c *computer) notes(name, kind string) string {
	c.T.Helper()
	var out bytes.Buffer
	if err := runQbs(c.Path("repos", name), []string{"notes", kind}, nil, &out, &bytes.Buffer{}); err != nil {
		c.T.Fatal(err)
	}
	return strings.TrimSuffix(out.String(), "\n")
}

func TestNewProjectSetsUpEverything(t *testing.T) {
	c := newComputer(t)
	steps, last := c.Create(recipeBox)
	if got := strings.Join(steps, ", "); got != allDone || last["project"] != "recipe-box" {
		t.Fatalf("got %s, then %v", got, last)
	}

	code := c.Path("repos", "recipe-box")
	if got := gitSays(t, code, "log", "--format=%s", "--name-only"); got != "chore: start the project\n\nREADME.md" {
		t.Errorf("first commit = %q", got)
	}
	if got := c.Read("repos", "recipe-box", "README.md"); got != "# Recipe box\n\nKeeps our recipes.\n" {
		t.Errorf("README = %q", got)
	}
	if got := gitSays(t, code, "status", "--porcelain"); got != "" {
		t.Errorf("Git sees what it should ignore: %s", got)
	}
	card := c.Read("vault", "recipe-box", "project.md")
	for _, want := range []string{"name: \"Recipe box\"\n", "code: \"~/repos/recipe-box\"\n", "notes: here\n", "save-online: true\n"} {
		if !strings.Contains(card, want) {
			t.Errorf("no %q in the card:\n%s", want, card)
		}
	}
	if made, _ := os.ReadDir(code); len(made) != 4 { // .git, .claude, README.md and docs
		t.Errorf("the code folder holds %v", made)
	}
	// Claude keeps what it remembers with the notes from the start.
	memory, err := filepath.EvalSymlinks(c.Path("vault", "recipe-box", "memory"))
	if err != nil {
		t.Fatal(err)
	}
	wrote, _ := json.Marshal(memory)
	if got := c.Read("repos", "recipe-box", ".claude", "settings.local.json"); got != `{"autoMemoryDirectory": `+string(wrote)+"}\n" {
		t.Errorf("Claude's settings = %q", got)
	}
	if _, err := os.Stat(filepath.Join(code, "docs", "agents", "backlog.md")); err != nil {
		t.Error("qbs init did not run:", err)
	}

	head := gitSays(t, code, "rev-parse", "HEAD")
	for _, at := range []string{c.Path("forge", "me", "recipe-box.git"), c.Path("github", "octo", "recipe-box")} {
		if got := gitSays(t, at, "rev-parse", "main", "next"); got != head+"\n"+head {
			t.Errorf("%s has %s, want %s twice", at, got, head)
		}
	}
	config := c.Read("repos", "recipe-box", ".git", "config")
	signsIn := runtime.GOOS == "windows"
	for _, want := range []string{c.origin("recipe-box"), "https://github.com/octo/recipe-box.git", "merge = refs/heads/main"} {
		if !strings.Contains(config, want) {
			t.Errorf("no %s in\n%s", want, config)
		}
	}
	if strings.Contains(config, forgejoToken) || !signsIn && strings.Contains(config, c.URL) {
		t.Errorf("the push address or token was kept:\n%s", config)
	}
	if signsIn { // later work needs no password
		t.Setenv("GIT_TERMINAL_PROMPT", "0")
		t.Setenv("GIT_ASKPASS", "")
		machine.Git(t, code, "commit", "-q", "--allow-empty", "-m", "feat: later work")
		machine.Git(t, code, "push", "-q")
		if got := gitSays(t, c.Path("forge", "me", "recipe-box.git"), "log", "-1", "--format=%s", "main"); got != "feat: later work" {
			t.Errorf("after a push Forgejo has %q", got)
		}
	}

	overview := machine.Request(c.Page, "GET", "http://localhost/api/overview", "").Body.String()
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
	setup := machine.Request(c.Page, "GET", "http://localhost/api/items/recipe-box/001-set-up-the-code-structure-and-checks", "").Body.String()
	for _, want := range []string{"Keeps our recipes.", "Go", "project-structure"} {
		if !strings.Contains(setup, want) {
			t.Errorf("item 001 does not say %q: %s", want, setup)
		}
	}
}

func TestNewProjectDoesOnlyWhatIsAskedFor(t *testing.T) {
	c := newComputer(t)
	steps, _ := c.Create(`{"name":"plain","about":"A thing.","code":"here"}`)
	if got := strings.Join(steps, ", "); got != "home done, code done, memories done, work done" {
		t.Errorf("got %s", got)
	}
	if len(c.Asked) > 0 {
		t.Errorf("Forgejo was asked %v", c.Asked)
	}
	if card := c.Read("vault", "plain", "project.md"); !strings.Contains(card, "save-online: false") {
		t.Errorf("the card lets its notes be saved online:\n%s", card)
	}
	steps, _ = c.Create(`{"name":"no copy","about":"A thing.","code":"server"}`)
	if got := strings.Join(steps, ", "); got != "home done, code done, memories done, forgejo done, work done" {
		t.Errorf("got %s", got)
	}
	if got := gitSays(t, c.Path("repos", "no-copy"), "config", "forgejo.mirror"); got != "no" {
		t.Errorf("forgejo.mirror = %q, so ship-staged would offer a copy", got)
	}
	if err := os.RemoveAll(c.Path("vault")); err != nil {
		t.Fatal(err)
	}
	c.Create(`{"name":"no vault","about":"A thing.","code":"here"}`)
	if to := c.notes("no-vault", "backlog"); to != c.Path("qbs-notes", "no-vault", "backlog") {
		t.Errorf("without a vault the notes are in %q", to)
	}
}

// straightToGitHub is recipeBox for someone without a Forgejo.
var straightToGitHub = strings.Replace(recipeBox, `"code":"server","copy":true`, `"code":"github"`, 1)

const gitHubDone = "home done, code done, memories done, github done, work done"

func TestNewProjectGoesStraightToGitHub(t *testing.T) {
	c := newComputer(t)
	// GitHub answers for a repository that had the name before it was renamed.
	if err := os.Mkdir(c.Path("github", "octo"), 0o755); err != nil {
		t.Fatal(err)
	}
	c.write("", "github", "octo", "recipe-box.renamed")
	// Someone who has Git keep passwords in a file did not ask for gh's token to be there.
	machine.Git(t, c.Home, "config", "--global", "credential.helper", "store")
	// Someone who has Git use SSH for GitHub may have a key that is locked now.
	machine.Git(t, c.Home, "config", "--global", "url.ssh://nowhere.invalid/.insteadOf", "https://github.com/")
	for _, run := range []string{"at first", "with nothing left to do"} {
		if steps, last := c.Create(straightToGitHub); strings.Join(steps, ", ") != gitHubDone || last["project"] != "recipe-box" {
			t.Fatalf("%s: got %v, then %v", run, steps, last)
		}
	}
	if len(c.Asked) > 0 {
		t.Errorf("Forgejo was asked %v", c.Asked)
	}

	code := c.Path("repos", "recipe-box")
	head := gitSays(t, code, "rev-parse", "HEAD")
	if got := gitSays(t, c.Path("github", "octo", "recipe-box"), "rev-parse", "main", "next"); got != head+"\n"+head {
		t.Errorf("GitHub has %s, want %s twice", got, head)
	}
	if got := gitSays(t, code, "config", "remote.origin.url"); got != "https://github.com/octo/recipe-box.git" {
		t.Errorf("origin = %q", got)
	}
	if config := c.Read("repos", "recipe-box", ".git", "config"); strings.Contains(config, gitHubToken) {
		t.Errorf("the token was kept:\n%s", config)
	}
	overview := machine.Request(c.Page, "GET", "http://localhost/api/overview", "").Body.String()
	if !strings.Contains(overview, `"onlyHere":false`) || !strings.Contains(overview, `"host":"GitHub","name":"octo/recipe-box"`) {
		t.Errorf("the page does not say that it is on GitHub: %s", overview)
	}
	first := machine.Request(c.Page, "GET", "http://localhost/api/items/recipe-box/001-set-up-the-code-structure-and-checks", "").Body.String()
	for _, want := range []string{".github/workflows/check.yml", "gh auth refresh --hostname github.com --scopes workflow"} {
		if !strings.Contains(first, want) {
			t.Errorf("item 001 does not say %q: %s", want, first)
		}
	}

	// Later work goes there without setting up anything else.
	machine.Git(t, c.Home, "config", "--global", "url.ssh://nowhere.invalid/.pushInsteadOf", "https://github.com/")
	machine.Git(t, code, "commit", "-q", "--allow-empty", "-m", "feat: later work")
	machine.Git(t, code, "push", "-q")
	if got := gitSays(t, c.Path("github", "octo", "recipe-box"), "log", "-1", "--format=%s", "main"); got != "feat: later work" {
		t.Errorf("after a push GitHub has %q", got)
	}
	if kept, err := os.ReadFile(c.Path(".git-credentials")); err == nil {
		t.Errorf("Git kept %q", kept)
	}

	long := strings.Repeat("words and ", 100)
	if steps, last := c.Create(`{"name":"long","about":"` + long + `","code":"github"}`); strings.Join(steps, ", ") != gitHubDone {
		t.Errorf("a long description: %v, then %v", steps, last)
	}
}

func TestNewProjectOnGitHubCanBeTriedAgain(t *testing.T) {
	for name, c := range map[string]struct {
		gh, git string // what fails, by gh or on the way of the code
		offline bool
		made    bool // whether the repository is there all the same
		says    string
	}{
		"not made":      {gh: "repo create", says: "octo/recipe-box was not made on GitHub"},
		"code refused":  {git: "GET /octo/recipe-box.git", made: true, says: "octo/recipe-box is on GitHub, but the code is not all there yet. GitHub did not take it"},
		"code cut off":  {git: "POST /octo/recipe-box.git", made: true, says: "the code is not all there yet"},
		"no connection": {offline: true, made: true, says: "GitHub does not answer. Is this computer online?"},
	} {
		t.Run(name, func(t *testing.T) {
			at := newComputer(t)
			if at.Offline = c.offline; c.git != "" {
				at.Fail[c.git] = http.StatusForbidden
			}
			if err := os.WriteFile(at.Path("github", "fail"), []byte(c.gh), 0o644); err != nil {
				t.Fatal(err)
			}
			if c.gh == "" {
				_ = os.Remove(at.Path("github", "fail"))
			}
			steps, last := at.Create(straightToGitHub)
			if strings.Join(steps, ", ") != "home done, code done, memories done, github failed" || !strings.Contains(last["text"], c.says) {
				t.Fatalf("got %v, then %v", steps, last)
			}
			if _, err := os.Stat(at.Path("github", "octo", "recipe-box")); (err == nil) != c.made {
				t.Errorf("the repository: %v, want made=%v", err, c.made)
			}
			if config := at.Read("repos", "recipe-box", ".git", "config"); strings.Contains(config, "[remote") {
				t.Errorf("the page would take the code for safe:\n%s", config)
			}
			_ = os.Remove(at.Path("github", "fail"))
			at.Offline = false
			clear(at.Fail)
			if steps, last := at.Create(straightToGitHub); strings.Join(steps, ", ") != gitHubDone {
				t.Errorf("got %v, then %v", steps, last)
			}
		})
	}
}

func TestNewProjectSaysHowToAllowWorkflowFiles(t *testing.T) {
	c := newComputer(t)
	dir, theirs := c.Path("repos", "recipe-box"), c.Path("github", "octo", "recipe-box")
	machine.Git(t, c.Home, "init", "-q", "-b", "main", dir)
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: start the project")
	machine.Git(t, c.Home, "init", "-q", "--bare", theirs)
	// GitHub's own words.
	hook := "#!/bin/sh\necho 'refusing to allow an OAuth App to create or update workflow `.github/workflows/check.yml` without `workflow` scope' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(theirs, "hooks", "pre-receive"), []byte(hook), 0o700); err != nil {
		t.Fatal(err)
	}
	if steps, last := c.Create(straightToGitHub); steps[len(steps)-1] != "github failed" || !strings.HasSuffix(last["text"], "then try again: gh auth refresh --hostname github.com --scopes workflow") {
		t.Errorf("got %v, then %v", steps, last)
	}
}

func TestNewProjectChangesPlaceOnlyBeforeTheCodeIsSomewhere(t *testing.T) {
	c := newComputer(t)
	c.Offline = true
	if steps, last := c.Create(straightToGitHub); steps[len(steps)-1] != "github failed" {
		t.Fatalf("got %v, then %v", steps, last)
	}
	if steps, last := c.Create(recipeBox); strings.Join(steps, ", ") != allDone {
		t.Errorf("GitHub did not take it, so the server may: %v, then %v", steps, last)
	}
	// The server's copy would overwrite there what the project does later.
	c.Offline = false
	if steps, last := c.Create(straightToGitHub); len(steps) > 0 || !strings.Contains(last["refusal"], "already chose another place") {
		t.Errorf("from the server to GitHub: %v, then %v", steps, last)
	}
	onlyHere := strings.Replace(recipeBox, `"code":"server","copy":true`, `"code":"here"`, 1)
	if steps, last := c.Create(onlyHere); len(steps) > 0 || !strings.Contains(last["refusal"], "already chose another place") {
		t.Errorf("from the server to this computer: %v, then %v", steps, last)
	}

	// A server that did not take the code has no say.
	for body, want := range map[string]string{straightToGitHub: "https://github.com/octo/recipe-box.git", onlyHere: ""} {
		c = newComputer(t)
		c.Fail["GET /me/recipe-box.git"] = http.StatusForbidden
		if steps, last := c.Create(recipeBox); steps[len(steps)-1] != "forgejo failed" {
			t.Fatalf("got %v, then %v", steps, last)
		}
		if steps, last := c.Create(body); last["project"] == "" {
			t.Errorf("after the server refused: %v, then %v", steps, last)
		}
		if got := gitSays(t, c.Path("repos", "recipe-box"), "config", "--default", "", "--get", "remote.origin.url"); got != want {
			t.Errorf("after the server refused, origin = %q, want %q", got, want)
		}
	}

	c = newComputer(t)
	c.Create(straightToGitHub)
	if steps, last := c.Create(recipeBox); len(steps) > 0 || !strings.Contains(last["refusal"], "already chose another place") || len(c.Asked) > 0 {
		t.Errorf("from GitHub to the server: %v, then %v, asked %v", steps, last, c.Asked)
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
	if steps, _ := c.Create(`{"name":"box","about":"A box.","code":"server"}`); strings.Join(steps, ", ") != "home done, code done, memories done, forgejo done, work done" {
		t.Errorf("got %v", steps)
	}
}

// localhost is 127.0.0.1 and also ::1, where any user can listen while Forgejo does not.
func TestForgejoTokenGoesToOneLocalhost(t *testing.T) {
	c := newComputer(t)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(c.URL, "http://"))
	listener, err := net.Listen("tcp6", "[::1]:"+port)
	if err != nil {
		t.Skip("no ::1 here: ", err)
	}
	another := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("another program was sent %s %s", r.Method, r.URL)
		http.Error(w, "no", http.StatusBadGateway)
	}))
	another.Listener.Close()
	another.Listener = listener
	another.Start()
	defer another.Close()
	// This qbs takes that name for the address Forgejo gives itself.
	usualName := "http://localhost:" + port
	machine.Git(t, c.Home, "config", "--global", "forgejo.url", usualName)
	c.Page = page(t, sync.OnceValues(func() (string, error) { return build(version, usualName, taken, nil) }), c.Path("repos"))
	if steps, last := c.Create(`{"name":"box","about":"A box.","code":"server"}`); strings.Join(steps, ", ") != "home done, code done, memories done, forgejo done, work done" {
		t.Errorf("got %v, then %v", steps, last)
	}
	c.change("disconnect-forgejo", "{}")
	if got := c.setup(); !strings.Contains(got, `"nearby":{"address":"`+usualName+`"`) {
		t.Errorf("not found, or not by its usual name: %s", got)
	}
}

func TestNewProjectRefusesANameInUse(t *testing.T) {
	c := newComputer(t)
	for _, dir := range []string{"repos/Lantern", "repos/other/.git", "vault/only-notes/specs/x", "vault/loose"} {
		if err := os.MkdirAll(c.Path(dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(c.Path("vault", "Capitals"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, note := range []string{"only-notes/specs/x/spec.md", "loose/idea.md", "Capitals/idea.md"} {
		if err := os.WriteFile(c.Path("vault", note), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"lantern", "Other", "Only notes", "Loose", "capitals", "", " ?! ", "レシピ"} {
		body, _ := json.Marshal(map[string]any{"name": name, "about": "A thing.", "code": "server"})
		if steps, last := c.Create(string(body)); len(steps) > 0 || last["refusal"] == "" {
			t.Errorf("%q: %v %v", name, steps, last)
		}
	}
	if _, last := c.Create(`{"name":"fine","code":"here"}`); last["refusal"] == "" {
		t.Error("a project with no description was made")
	}
	entries, _ := os.ReadDir(c.Path("repos"))
	if len(entries) != 2 || len(c.Asked) > 0 {
		t.Errorf("something was made: %v %v", entries, c.Asked)
	}
}

func TestNewProjectCanBeTriedAgain(t *testing.T) {
	for at, done := range map[string]string{
		"GET /api/v1/repos/me/recipe-box":               "home done, code done, memories done, forgejo failed",
		"POST /api/v1/user/repos":                       "home done, code done, memories done, forgejo failed",
		"POST /me/recipe-box.git":                       "home done, code done, memories done, forgejo failed",
		"GET /api/v1/repos/me/recipe-box/push_mirrors":  "home done, code done, memories done, forgejo done, github failed",
		"POST /api/v1/repos/me/recipe-box/push_mirrors": "home done, code done, memories done, forgejo done, github failed",
	} {
		t.Run(at, func(t *testing.T) {
			c := newComputer(t)
			c.Fail[at] = http.StatusForbidden
			if steps, last := c.Create(recipeBox); strings.Join(steps, ", ") != done || last["text"] == "" {
				t.Fatalf("got %v, then %v", steps, last)
			}
			delete(c.Fail, at)
			// A second try, and a third with nothing left to do.
			for range 2 {
				if steps, last := c.Create(recipeBox); strings.Join(steps, ", ") != allDone {
					t.Fatalf("got %v, then %v", steps, last)
				}
			}
			if items, _ := os.ReadDir(c.Path("vault", "recipe-box", "backlog", "items")); len(items) != 3 {
				t.Errorf("%d items, want 3", len(items))
			}
			if keys := strings.Count(c.Read("github", "octo", "recipe-box", "keys"), "KEY"); keys != 1 {
				t.Errorf("GitHub has %d keys, want 1", keys)
			}
		})
	}
}

func TestNewProjectCanBeTriedAgainAfterGitHubFails(t *testing.T) {
	for _, at := range []string{"repo create", "key="} {
		t.Run(at, func(t *testing.T) {
			c := newComputer(t)
			fail := c.Path("github", "fail")
			if err := os.WriteFile(fail, []byte(at), 0o644); err != nil {
				t.Fatal(err)
			}
			if steps, last := c.Create(recipeBox); steps[len(steps)-1] != "github failed" {
				t.Fatalf("got %v, then %v", steps, last)
			}
			if err := os.Remove(fail); err != nil {
				t.Fatal(err)
			}
			if steps, last := c.Create(recipeBox); strings.Join(steps, ", ") != allDone {
				t.Errorf("got %v, then %v", steps, last)
			}
		})
	}
}

func TestNewProjectKeepsItsNotesInTheNotesFolder(t *testing.T) {
	c := newComputer(t)
	if steps, last := c.Create(`{"name":"box","about":"A box.","code":"here","first":["Open it"]}`); last["project"] != "box" {
		t.Fatalf("got %v, then %v", steps, last)
	}
	home, code, tree := c.Path("vault", "box"), c.Path("repos", "box"), c.Path("trees", "side")
	machine.Git(t, code, "worktree", "add", "-q", "-b", "side", tree)
	// An old skill may leave folders in the code. They hide nothing.
	writeFiles(t, code, map[string]string{".research/one/stray.md": "# Stray", ".backlog/items/001-stray.md": "---\ntitle: Stray\nstatus: open\n---\n"})
	writeFiles(t, home, map[string]string{"specs/one/spec.md": "# The spec", "research/one/note.md": "# The research"})

	var out bytes.Buffer
	if err := runQbs(tree, []string{"backlog", "new", "From a worktree"}, nil, &out, &bytes.Buffer{}); err != nil || out.String() != filepath.Join(home, "backlog", "items", "003-from-a-worktree.md")+"\n" {
		t.Errorf("backlog new in a worktree: %q, %v", out.String(), err)
	}
	overview := machine.Request(c.Page, "GET", "http://localhost/api/overview", "").Body.String()
	for _, want := range []string{"Open it", "From a worktree", "The spec", "The research", `"notesDir":"~/vault/box"`} {
		if !strings.Contains(overview, want) {
			t.Errorf("no %q in %s", want, overview)
		}
	}
	if strings.Contains(overview, "Stray") {
		t.Errorf("the page shows what lies beside the code: %s", overview)
	}

	if err := os.RemoveAll(code); err != nil {
		t.Fatal(err)
	}
	if got := c.Read("vault", "box", "specs", "one", "spec.md"); got != "# The spec" {
		t.Errorf("the notes went with the code: %q", got)
	}
	if steps, last := c.Create(`{"name":"box","about":"Another box.","code":"here"}`); len(steps) > 0 || last["refusal"] == "" {
		t.Errorf("another project got its notes: %v, then %v", steps, last)
	}
	// Nor once new notes go elsewhere, since the user may come back to this folder.
	c.change("notes-folder", fmt.Sprintf(`{"path":%q}`, c.Path("elsewhere")))
	if steps, last := c.Create(`{"name":"box","about":"Another box.","code":"here"}`); len(steps) > 0 || last["refusal"] == "" {
		t.Errorf("with its notes in an earlier folder: %v, then %v", steps, last)
	}
}

// Two projects may have one name in two folders, but only one folder of notes.
func TestNewProjectLeavesTheCardOfAnotherProjectAlone(t *testing.T) {
	c := newComputer(t)
	card := "---\nname: \"Box\"\ncode: \"~/work/box\"\nnotes: here\n---\n"
	writeFiles(t, c.Home, map[string]string{"work/box/README.md": "# Box", "vault/box/project.md": card})
	body := `{"name":"box","about":"A box.","code":"here"}`
	if steps, last := c.Create(body); len(steps) > 0 || last["refusal"] == "" {
		t.Errorf("got %v, then %v", steps, last)
	}
	dir := c.Path("repos", "box")
	machine.Git(t, c.Home, "init", "-q", "-b", "main", dir)
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: start the project")
	if steps, last := c.Create(body); len(steps) > 0 || last["refusal"] == "" {
		t.Errorf("one that was started: %v, then %v", steps, last)
	}
	if got := c.Read("vault", "box", "project.md"); got != card {
		t.Errorf("the card now says %s", got)
	}
}

// What an earlier qbs or the new-project skill made goes on working.
func TestNewProjectFinishesOneThatHasNotesBesideItsCode(t *testing.T) {
	c := newComputer(t)
	dir := c.Path("repos", "box")
	machine.Git(t, c.Home, "init", "-q", "-b", "main", dir)
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: start the project")
	writeFiles(t, dir, map[string]string{".specs/one/spec.md": "# Mine"})
	if steps, last := c.Create(`{"name":"box","about":"A box.","code":"here"}`); last["project"] != "box" {
		t.Fatalf("got %v, then %v", steps, last)
	}
	if got := c.notes("box", "specs"); got != filepath.Join(dir, ".specs") {
		t.Errorf("its specs are now in %s", got)
	}
	if items, _ := os.ReadDir(filepath.Join(dir, ".backlog", "items")); len(items) != 1 {
		t.Errorf("%d items with them, want 1", len(items))
	}
}

func TestNewProjectDropsTheLinksOfAnEarlierQbs(t *testing.T) {
	c := newComputer(t)
	dir := c.Path("repos", "box")
	machine.Git(t, c.Home, "init", "-q", "-b", "main", dir)
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: start the project")
	writeFiles(t, c.Home, map[string]string{"vault/box/specs/one/spec.md": "# Mine"})
	for _, kind := range []string{"specs", "backlog"} {
		if err := os.MkdirAll(c.Path("vault", "box", kind), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(c.Path("vault", "box", kind), filepath.Join(dir, "."+kind)); err != nil {
			t.Skip("no symbolic links here: ", err)
		}
	}
	if steps, last := c.Create(`{"name":"box","about":"A box.","code":"here"}`); last["project"] != "box" {
		t.Fatalf("got %v, then %v", steps, last)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".[^gc]*")); len(left) > 0 {
		t.Errorf("left %v in the code", left)
	}
	if got := c.Read("vault", "box", "specs", "one", "spec.md"); got != "# Mine" {
		t.Errorf("the spec is now %q", got)
	}
}

func TestNewProjectClearsAFolderThatWasOnlyStarted(t *testing.T) {
	c := newComputer(t)
	dir := c.Path("repos", "recipe-box")
	machine.Git(t, c.Home, "init", "-q", "-b", "main", dir)
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: start the project")
	if err := os.MkdirAll(filepath.Join(dir, ".backlog", "items"), 0o755); err != nil {
		t.Fatal(err)
	}
	if steps, last := c.Create(recipeBox); strings.Join(steps, ", ") != allDone {
		t.Fatalf("got %v, then %v", steps, last)
	}
	if items, _ := os.ReadDir(c.Path("vault", "recipe-box", "backlog", "items")); len(items) != 3 {
		t.Errorf("%d items in the vault, want 3", len(items))
	}
	if _, err := os.Lstat(filepath.Join(dir, ".backlog")); err == nil {
		t.Error("an empty .backlog is left in the code")
	}
}

// gitHubHas puts a repository with someone's work in it on GitHub.
func (c *computer) gitHubHas(name string) {
	c.T.Helper()
	work, at := c.Path("work"), c.Path("github", "octo", name)
	machine.Git(c.T, c.Home, "init", "-q", "-b", "main", work)
	machine.Git(c.T, work, "commit", "-q", "--allow-empty", "-m", "mine")
	machine.Git(c.T, c.Home, "init", "-q", "--bare", "-b", "main", at)
	machine.Git(c.T, work, "push", "-q", at, "main")
}

func TestNewProjectLeavesOtherRepositoriesAlone(t *testing.T) {
	c := newComputer(t)
	c.gitHubHas("on-github")
	for _, at := range []string{c.Path("forge", "me", "on-forge.git"), c.Path("github", "octo", "public")} {
		machine.Git(t, c.Home, "init", "-q", "--bare", "-b", "main", at)
	}
	machine.Git(t, c.Path("work"), "push", "-q", c.Path("forge", "me", "on-forge.git"), "main")
	if err := os.WriteFile(c.Path("github", "octo", "public", "public"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"on forge", "on github", "public"} {
		for _, code := range []string{`"github"`, `"server","copy":true`} {
			if name == "on forge" && code == `"github"` {
				continue // it is free there
			}
			steps, last := c.Create(fmt.Sprintf(`{"name":%q,"about":"A thing.","code":%s}`, name, code))
			if len(steps) > 0 || !strings.Contains(last["refusal"], "already") || !strings.Contains(last["refusal"], "Choose another name") {
				t.Errorf("%s, code %s: %v, then %v", name, code, steps, last)
			}
		}
	}
	for _, at := range []string{c.Path("forge", "me", "on-forge.git"), c.Path("github", "octo", "on-github")} {
		if got := gitSays(t, at, "log", "--all", "--format=%s"); got != "mine" {
			t.Errorf("%s now holds %q", at, got)
		}
	}
	for _, folder := range []string{"repos", "vault"} {
		if made, _ := os.ReadDir(c.Path(folder)); len(made) > 0 {
			t.Errorf("made %v in %s", made, folder)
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
		c.Page.ServeHTTP(rec, req)
		if rec.Code < 400 {
			t.Errorf("%s = %d %s", name, rec.Code, rec.Body)
		}
	}
	if entries, _ := os.ReadDir(c.Path("repos")); len(entries) > 0 {
		t.Errorf("made %v", entries)
	}
	if got := machine.Request(c.Page, "GET", "http://localhost/", "").Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("another website may show the page inside its own: X-Frame-Options %q", got)
	}
	// The token goes only to this computer, or over https.
	machine.Git(t, c.Home, "config", "--global", "forgejo.url", "http://forge.example")
	if setup := machine.Request(c.Page, "GET", "http://localhost/api/setup", "").Body.String(); !strings.Contains(setup, `"forgejo":{"account":"","problem":"`) || strings.Contains(setup, `"forgejo":{"account":"","problem":""`) {
		t.Errorf("setup = %s", setup)
	}
}
