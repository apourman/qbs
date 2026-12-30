package qbs_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/machine"
)

const forgejoImage = "data.forgejo.org/forgejo/forgejo"

// realForgejo starts a Forgejo of its own, which also plays GitHub: inside it,
// github.com is itself. The user me has the project, and octo has the copies.
//
// It uses an image this computer already has, from $QBS_TEST_FORGEJO or
// forgejoImage, and skips the test without one. To get one:
// podman pull data.forgejo.org/forgejo/forgejo:17-rootless
func realForgejo(t *testing.T) (url string, token func(user, scopes string) string) {
	t.Helper()
	program, err := exec.LookPath("podman")
	if err != nil {
		t.Skip("no podman to run a Forgejo with; a plain Windows has no Linux containers")
	}
	env := os.Environ() // the test changes HOME, where podman keeps its images
	podman := func(args ...string) (string, error) {
		cmd := exec.Command(program, args...)
		cmd.Env = env
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	image := os.Getenv("QBS_TEST_FORGEJO")
	if image == "" {
		image, _ = podman("images", "-q", forgejoImage)
		if image, _, _ = strings.Cut(image, "\n"); image == "" {
			t.Skip("no Forgejo image here")
		}
	}
	name := "qbs-test-" + strings.ToLower(rand.Text()[:10])
	if out, err := podman("run", "-d", "--rm", "--name", name, "-p", "127.0.0.1::3000", "--add-host", "github.com:127.0.0.1",
		"--sysctl", "net.ipv4.ip_unprivileged_port_start=0", "-e", "FORGEJO__server__SSH_LISTEN_PORT=22",
		"-e", "FORGEJO__security__INSTALL_LOCK=true", "-e", "FORGEJO__database__DB_TYPE=sqlite3",
		"-e", "FORGEJO__migrations__ALLOW_LOCALNETWORKS=true", image); err != nil {
		t.Fatalf("start Forgejo: %v %s", err, out)
	}
	t.Cleanup(func() { _, _ = podman("rm", "-f", "-v", "-t", "0", name) })
	at, err := podman("port", name, "3000")
	if err != nil {
		t.Fatal(err)
	}
	url = "http://" + at
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if res, err := http.Get(url + "/api/v1/version"); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("Forgejo did not start")
		}
	}
	for _, user := range []string{"me", "octo"} {
		if out, err := podman("exec", name, "forgejo", "admin", "user", "create", "--username", user, "--random-password", "--email", user+"@example.com", "--must-change-password=false"); err != nil {
			t.Fatalf("add %s: %v %s", user, err, out)
		}
	}
	return url, func(user, scopes string) string {
		token, err := podman("exec", name, "forgejo", "admin", "user", "generate-access-token", "--username", user, "--token-name", rand.Text(), "--scopes", scopes, "--raw")
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
}

// api calls Forgejo as the user token belongs to.
func api(t *testing.T, url, token, method, path string, body any) (map[string]any, int) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, err := http.NewRequest(method, url+"/api/v1"+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(res.Body)
	if bytes.HasPrefix(answer, []byte("[")) {
		answer = []byte(`{"list":` + string(answer) + `}`)
	}
	var said map[string]any
	_ = json.Unmarshal(answer, &said)
	return said, res.StatusCode
}

// ghFor answers what a gh signed in as octo would, from Forgejo.
func ghFor(t *testing.T, url, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		args := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		value := func(name string) string {
			for _, arg := range args {
				if v, ok := strings.CutPrefix(arg, name+"="); ok {
					return v
				}
			}
			return ""
		}
		switch what := strings.Join(args[:2], " "); {
		case what == "api user":
			fmt.Fprintln(w, "octo")
		case what == "repo view":
			found, status := api(t, url, token, "GET", "/repos/"+args[2], nil)
			if status == http.StatusNotFound {
				http.Error(w, "GraphQL: Could not resolve to a Repository with the name '"+args[2]+"'. (repository)", status)
				return
			}
			fmt.Fprintf(w, `{"nameWithOwner":%q,"isPrivate":%v,"isEmpty":%v}`, found["full_name"], found["private"], found["empty"])
		case what == "repo create":
			api(t, url, token, "POST", "/user/repos", map[string]any{"name": strings.TrimPrefix(args[2], "octo/"), "private": args[3] == "--private", "default_branch": "main"})
		case strings.HasSuffix(args[1], "/keys") && value("key") != "":
			if said, status := api(t, url, token, "POST", "/"+args[1], map[string]any{"title": value("title"), "key": value("key"), "read_only": value("read_only") != "false"}); status != http.StatusCreated {
				http.Error(w, fmt.Sprint(said), status)
			}
		case strings.HasSuffix(args[1], "/keys"):
			keys, _ := api(t, url, token, "GET", "/"+args[1], nil)
			for _, key := range keys["list"].([]any) {
				fmt.Fprintln(w, key.(map[string]any)["key"])
			}
		case strings.HasSuffix(args[1], "/tags"):
			said, _ := api(t, url, token, "GET", "/"+args[1], nil)
			list, _ := said["list"].([]any)
			for _, one := range list {
				tag := one.(map[string]any)
				fmt.Fprintln(w, tag["name"], tag["commit"].(map[string]any)["sha"])
			}
		case strings.HasSuffix(args[1], "/branches"):
			said, _ := api(t, url, token, "GET", "/"+args[1], nil)
			list, _ := said["list"].([]any)
			for _, one := range list {
				branch := one.(map[string]any)
				fmt.Fprintln(w, branch["name"], branch["commit"].(map[string]any)["id"])
			}
		case strings.Contains(args[1], "/commits/"):
			branch, status := api(t, url, token, "GET", "/"+strings.Replace(args[1], "/commits/", "/branches/", 1), nil)
			if status != http.StatusOK {
				http.Error(w, "gh: Git Repository is empty. (HTTP 409)", http.StatusConflict)
				return
			}
			fmt.Fprintln(w, branch["commit"].(map[string]any)["id"])
		default:
			http.Error(w, "unexpected: gh "+strings.Join(args, " "), http.StatusTeapot)
		}
	})
}

func TestNewProjectWithARealForgejo(t *testing.T) {
	url, token := realForgejo(t)
	mine, theirs := token("me", "write:repository,write:user"), token("octo", "write:repository,write:user")
	c := newComputer(t)
	gh := httptest.NewServer(ghFor(t, url, theirs))
	defer gh.Close()
	use := func(token string) string {
		said := machine.Request(c.Page, "POST", "http://localhost/api/setup/forgejo", `{"address":"`+url+`/","token":"`+token+`"}`).Body.String()
		if strings.Contains(said, token) {
			t.Errorf("the page was sent the token: %s", said)
		}
		return said
	}
	script := "#!/bin/sh\nout=$(printf '%s\\n' \"$@\" | curl -s -w '\\n%{http_code}' --data-binary @- " + gh.URL + ")\ncode=${out##*\n}; out=${out%\n*}\n[ \"$code\" -lt 400 ] || { echo \"$out\" >&2; exit 1; }\nprintf '%s\\n' \"$out\"\n"
	machine.Script(t, c.Path("bin", "gh"), script)
	// This qbs takes the real one for the address Forgejo gives itself.
	c.Page = page(t, sync.OnceValues(func() (string, error) { return build(version, url, taken, nil) }), c.Path("repos"))

	c.change("disconnect-forgejo", "{}")
	if got := c.setup(); !strings.Contains(got, `"nearby":{"address":"`+url+`","version":"1`) {
		t.Errorf("it was not found: %s", got)
	}
	for _, wrong := range []string{"0123456789012345678901234567890123456789", token("me", "write:repository")} {
		if said := use(wrong); !strings.Contains(said, "does not accept this token") {
			t.Errorf("a token that does not work: %s", said)
		}
	}
	// A token that may not make repositories is explained, and nothing is lost.
	use(token("me", "read:user,read:repository"))
	if steps, last := c.Create(recipeBox); steps[len(steps)-1] != "forgejo failed" || !strings.Contains(last["text"], "The saved Forgejo token may not do this") {
		t.Errorf("with a weak token: %v, then %v", steps, last)
	}
	if said := use(mine); said != nothingWrong {
		t.Fatal(said)
	}
	for _, run := range []string{"after a failure", "with nothing left to do"} {
		if steps, last := c.Create(recipeBox); strings.Join(steps, ", ") != allDone || strings.Contains(fmt.Sprint(last), mine) {
			t.Fatalf("%s: %v, then %v", run, steps, last)
		}
	}

	code := c.Path("repos", "recipe-box")
	heads := func(owner, token string) string {
		var said []string
		for _, branch := range []string{"main", "next"} {
			found, _ := api(t, url, token, "GET", "/repos/"+owner+"/recipe-box/branches/"+branch, nil)
			if commit, ok := found["commit"].(map[string]any); ok {
				said = append(said, fmt.Sprint(commit["id"]))
			}
		}
		return strings.Join(said, " ")
	}
	// Forgejo does part of its work on a push after it has answered.
	await := func(what, owner, token, want string) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); heads(owner, token) != want; time.Sleep(200 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s has %s, want %s", what, heads(owner, token), want)
			}
		}
	}
	head := gitSays(t, code, "rev-parse", "HEAD")
	for owner, token := range map[string]string{"me": mine, "octo": theirs} {
		repository, _ := api(t, url, token, "GET", "/repos/"+owner+"/recipe-box", nil)
		if repository["private"] != true || repository["default_branch"] != "main" || heads(owner, token) != head+" "+head {
			t.Errorf("%s has private %v, default %v and %s, want %s twice", owner, repository["private"], repository["default_branch"], heads(owner, token), head)
		}
		if _, status := api(t, url, "", "GET", "/repos/"+owner+"/recipe-box", nil); status == http.StatusOK {
			t.Errorf("anyone can see %s's repository", owner)
		}
	}
	mirrors, _ := api(t, url, mine, "GET", "/repos/me/recipe-box/push_mirrors", nil)
	keys, _ := api(t, url, theirs, "GET", "/repos/octo/recipe-box/keys", nil)
	if m, k := len(mirrors["list"].([]any)), len(keys["list"].([]any)); m != 1 || k != 1 {
		t.Errorf("%d mirrors and %d keys after three runs, want one of each", m, k)
	}

	// later adds work to the project, saves it in Forgejo and returns what both should then have.
	later := func(message string) string {
		t.Helper()
		machine.Git(t, code, "commit", "-q", "--allow-empty", "-m", message)
		if runtime.GOOS == "windows" { // the project signs in with the token by itself there
			t.Setenv("GIT_TERMINAL_PROMPT", "0")
			t.Setenv("GIT_ASKPASS", "")
			machine.Git(t, code, "push", "-q")
		} else {
			sign := "http.extraHeader=Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("me:"+mine))
			machine.Git(t, code, "-c", sign, "push", "-q", url+"/me/recipe-box.git", "main")
		}
		return gitSays(t, code, "rev-parse", "HEAD") + " " + head
	}
	// Later work reaches the copy by itself.
	await("the copy", "octo", theirs, later("feat: later work"))

	// The page's switch: off ends the sending, and on again brings the copy up to date, with
	// the key from before still on the repository.
	press := func(what string) {
		t.Helper()
		if said := machine.Request(c.Page, "POST", "http://localhost/api/copies/recipe-box/"+what, "{}").Body.String(); said != nothingWrong {
			t.Fatal(what, ": ", said)
		}
	}
	press("stop")
	if left, _ := api(t, url, mine, "GET", "/repos/me/recipe-box/push_mirrors", nil); len(left["list"].([]any)) != 0 {
		t.Errorf("switched off, and Forgejo still sends: %v", left)
	}
	want := later("feat: work while it was off")
	press("copy")
	await("the copy, switched on again", "octo", theirs, want)

	// A renamed repository leaves its old name free.
	if _, status := api(t, url, mine, "PATCH", "/repos/me/recipe-box", map[string]any{"name": "recipes"}); status != http.StatusOK {
		t.Fatalf("rename: %d", status)
	}
	for _, dir := range []string{code, c.Path("vault", "recipe-box")} {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}
	// Without the copy: the repository on GitHub still has the old name.
	steps, last := c.Create(strings.Replace(recipeBox, `"copy":true`, `"copy":false`, 1))
	if got := strings.Join(steps, ", "); got != "home done, code done, forgejo done, work done" {
		t.Fatalf("with the old name: %v, then %v", steps, last)
	}
	// This client follows redirects, so only the name tells the two apart.
	if made, _ := api(t, url, mine, "GET", "/repos/me/recipe-box", nil); made["full_name"] != "me/recipe-box" {
		t.Errorf("under the old name is %v", made["full_name"])
	}
	head = gitSays(t, code, "rev-parse", "HEAD")
	await("the new repository", "me", mine, head+" "+head)
}
