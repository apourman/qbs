package qbs_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	files "github.com/apourman/qbs/core/shared/data"
	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// savesNotes gives c the note that an automatic save of its notes leaves.
func (c *computer) savesNotes() {
	c.T.Helper()
	c.write("**No problems.**\n", "vault", "Saving status.md")
}

func (c *computer) write(content string, parts ...string) {
	c.T.Helper()
	if err := os.WriteFile(c.Path(parts...), []byte(content), 0o600); err != nil {
		c.T.Fatal(err)
	}
}

// isNew takes away what someone who starts with qbs does not have yet.
func (c *computer) isNew() {
	c.T.Helper()
	c.Version = ""
	for _, name := range []string{"vault", ".config", ".gitconfig", "bin/gh", "bin/gh.exe"} {
		if err := os.RemoveAll(c.Path(name)); err != nil {
			c.T.Fatal(err)
		}
	}
	// Git must still be found, and the gh of whoever runs the test must not.
	git, err := exec.LookPath("git")
	path := c.Path("bin")
	switch {
	case err != nil:
	case runtime.GOOS == "windows": // its git.exe works only in its own folder, which has no gh
		path += string(os.PathListSeparator) + filepath.Dir(git)
	default:
		err = os.Symlink(git, c.Path("bin", "git"))
	}
	if err != nil {
		c.T.Fatal(err)
	}
	c.T.Setenv("PATH", path)
	// Where gh's installer for Windows puts it, which qbs looks in too. Windows gives a
	// program that starts the ProgramFiles that ProgramW6432 names.
	c.T.Setenv("ProgramFiles", c.Path("programs"))
	c.T.Setenv("ProgramW6432", c.Path("programs"))
}

// installer is a program that adds software to this system, and the command with which
// it adds gh.
func installer() (name, command string) {
	if runtime.GOOS == "windows" {
		return "winget", "winget install --id GitHub.cli --source winget"
	}
	return "pacman", "sudo pacman -S github-cli"
}

// has gives c the program name, which does nothing.
func (c *computer) has(name string) {
	c.T.Helper()
	c.write("", "bin", machine.Exe(name))
	if err := os.Chmod(c.Path("bin", machine.Exe(name)), 0o700); err != nil {
		c.T.Fatal(err)
	}
}

func (c *computer) setup() string {
	c.T.Helper()
	said := machine.Request(c.Page, "GET", "http://localhost/api/setup", "").Body.String()
	if strings.Contains(said, forgejoToken) {
		c.T.Errorf("the page was sent the token: %s", said)
	}
	return strings.TrimSpace(said)
}

const nothingWrong = `{"refusal":""}` + "\n"

// change changes the setup and returns the answer, which may never hold a token.
func (c *computer) change(what, body string) string {
	c.T.Helper()
	said := machine.Request(c.Page, "POST", "http://localhost/api/setup/"+what, body).Body.String()
	if strings.Contains(said, forgejoToken) {
		c.T.Errorf("the page was sent the token: %s", said)
	}
	return said
}

func TestSetupShowsWhatThisComputerHas(t *testing.T) {
	c := newComputer(t)
	if got, want := c.setup(), `{"folder":"~/repos","notes":"~/vault","notesNew":false,"code":"server","chosen":false,`+
		`"forgejo":{"account":"me","problem":"","broken":false,"newToken":false,"address":"`+c.URL+`","missing":false,"install":""},"github":{"account":"octo","problem":"","broken":false,"newToken":false,"address":"","missing":false,"install":""},`+
		`"nearby":{"address":"","version":""},`+
		`"author":{"name":"me","email":"me@example.com"},"gitProblem":"","settingsProblem":"","bundled":{"possible":false,"connected":false},"firstStart":"",`+
		`"git":{"missing":false,"brought":"","newer":false,"download":`+strconv.FormatInt(files.NewOwnGit("").Release.Size, 10)+`}}`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	c.Fail["GET /api/v1/user"] = http.StatusUnauthorized
	c.write("api user", "github", "fail")
	if got := c.setup(); strings.Count(got, `"broken":true`) != 2 || strings.Count(got, `"newToken":true`) != 1 || !strings.Contains(got, "Check again later. gh: no (HTTP 403)") {
		t.Errorf("connections that no longer work: %s", got)
	}

	c.isNew()
	got := c.setup()
	for _, want := range []string{`"notes":"~/qbs-notes","notesNew":true,"code":"github"`, "gh, is not installed", `"missing":true,"install":""`, `"author":{"name":"","email":""},"gitProblem":""`} {
		if !strings.Contains(got, want) {
			t.Errorf("someone new: no %s in %s", want, got)
		}
	}
	if strings.Contains(got, `"broken":true`) {
		t.Errorf("what was never connected counts as broken: %s", got)
	}
	t.Run("how to install gh", func(t *testing.T) {
		name, command := "apt", `sudo apt update \u0026\u0026 sudo apt install gh`
		if runtime.GOOS == "windows" {
			name, command = installer()
			c.has("apt") // some other program's, which adds no gh to Windows
		}
		c.has(name)
		if got := c.setup(); !strings.Contains(got, `"install":"`+command+`"`) {
			t.Errorf("it does not say how to install gh: %s", got)
		}
	})
	t.Run("gh that was installed while qbs ran", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("only the Windows installer puts gh where a running program does not look")
		}
		dir := c.Path("programs", "GitHub CLI")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		machine.Script(t, filepath.Join(dir, "gh"), "#!/bin/sh\necho octo\n")
		if got := c.setup(); !strings.Contains(got, `"github":{"account":"octo"`) {
			t.Errorf("it was not found: %s", got)
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	})
	t.Setenv("PATH", c.Home)
	if got := c.setup(); !strings.Contains(got, `"gitProblem":"the program git is not installed on this computer"`) {
		t.Errorf("without Git: %s", got)
	} else if strings.Contains(got, `"broken":true`) {
		t.Errorf("without Git, nothing was connected: %s", got)
	}
}

func TestSetupChanges(t *testing.T) {
	c := newComputer(t)
	c.write("[user]\n\tname = one\n\tname = two\n", ".gitconfig")
	c.write("x", "file")
	for _, step := range [][3]string{
		{"code", `{"code":"here"}`, nothingWrong},
		{"code", `{"code":"moon"}`, "Choose GitHub"},
		{"author", `{"name":" --unset ","email":"sam@example.com"}`, nothingWrong},
		{"author", `{"name":"Sam","email":"sam"}`, "Write an email"},
		// As this system writes a path in the home folder.
		{"notes", `{"folder":` + strconv.Quote("~"+string(filepath.Separator)+"new") + `}`, nothingWrong},
		{"notes", `{"folder":" ~/new/notes/ "}`, nothingWrong},
		{"notes", `{"folder":"notes"}`, "Write the whole path"},
		{"notes", `{"folder":"~/repos"}`, "Your code folders"},
		{"notes", `{"folder":"~/file"}`, "is a file"},
		{"notes", `[]`, "not a change"},
	} {
		if got := c.change(step[0], step[1]); !strings.Contains(got, step[2]) {
			t.Errorf("%s %s = %s, want %s", step[0], step[1], got, step[2])
		}
	}
	got := c.setup()
	for _, want := range []string{`"notes":"~/new/notes","notesNew":false,"code":"here","chosen":true`, `"author":{"name":"--unset","email":"sam@example.com"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	t.Run("the settings are the user's to read", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no permission bits that say who may read a file")
		}
		if info, err := os.Stat(c.Path(".config", "qbs", "settings.json")); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("others can read the settings: %v, %v", info, err)
		}
	})
	if left, _ := os.ReadDir(c.Path("new", "notes")); len(left) > 0 {
		t.Errorf("trying the folder left %v", left)
	}

	c.Create(`{"name":"box","about":"A box.","code":"here"}`)
	if to := c.notes("box", "specs"); to != c.Path("new", "notes", "box", "specs") {
		t.Errorf("a new project's notes are in %q", to)
	}
	if got := gitSays(t, c.Path("repos", "box"), "log", "--format=%an %ae"); got != "--unset sam@example.com" {
		t.Errorf("its first commit is by %s", got)
	}

	for _, damaged := range []string{`{"code":"moon"}`, `{"notes":"~/notes"}`, `{"code":`} {
		c.write(damaged, ".config", "qbs", "settings.json")
		if got := c.setup(); !strings.Contains(got, "Correct or delete") || !strings.Contains(got, `{"folder":"~/repos","notes":"","notesNew":false,"code":"github"`) {
			t.Errorf("%s: %s", damaged, got)
		}
	}
	if got := c.change("code", `{"code":"server"}`); !strings.Contains(got, "Correct or delete") || c.Read(".config", "qbs", "settings.json") != `{"code":` {
		t.Errorf("it wrote over a damaged file: %s", got)
	}
}

func TestSetupConnectsForgejo(t *testing.T) {
	c := newComputer(t)
	c.isNew()
	c.Version = "17.0.2+gitea-1.22.0"
	if got := c.setup(); !strings.Contains(got, `"nearby":{"address":"`+c.URL+`","version":"17.0.2"}`) {
		t.Errorf("it was not found: %s", got)
	}

	// Others that answer. The first sends whoever asks on to the real one.
	other := func(answer http.HandlerFunc) string {
		server := httptest.NewServer(answer)
		t.Cleanup(server.Close)
		return server.URL
	}
	elsewhere := other(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, c.URL+r.URL.Path, http.StatusTemporaryRedirect)
	})
	website := other(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<h1>Hi</h1>")) })
	gone := httptest.NewServer(nil)
	gone.Close()
	connect := func(address, token string) string {
		t.Helper()
		return c.change("forgejo", `{"address":"`+address+`","token":"`+token+`"}`)
	}
	c.Asked = nil
	for _, wrong := range [][3]string{
		{"", forgejoToken, "whole address"},
		{"http://git.example.com", forgejoToken, "must start with https"},
		{c.URL, "", "the whole token"},
		{gone.URL, forgejoToken, "does not answer"},
		{elsewhere, forgejoToken, "is not Forgejo"},
		{website, forgejoToken, "is not Forgejo"},
	} {
		if got := connect(wrong[0], wrong[1]); !strings.Contains(got, wrong[2]) {
			t.Errorf("%s with %q: %s, want %q", wrong[0], wrong[1], got, wrong[2])
		}
	}
	if len(c.Asked) > 0 {
		t.Errorf("the token went on to another server: %v", c.Asked)
	}
	if got := connect(c.URL, "another"); !strings.Contains(got, "does not accept this token") {
		t.Errorf("a wrong token: %s", got)
	}
	c.Fail["GET /api/v1/user"] = http.StatusInternalServerError
	if got := connect(c.URL, forgejoToken); !strings.Contains(got, "answered 500: no: token (token)") {
		t.Errorf("a Forgejo that fails: %s", got)
	}
	delete(c.Fail, "GET /api/v1/user")
	if _, err := os.Stat(c.Path(".gitconfig")); err == nil {
		t.Error(".gitconfig was written before it worked")
	}
	// qbs app keeps its own key and the record of where it listens there.
	if err := filepath.WalkDir(c.Path(".config"), func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && path != c.Path(".config", "qbs", "app-key") && filepath.Dir(path) != c.Path(".config", "qbs", "apps") {
			t.Errorf("%s was written before it worked", path)
		}
		return err
	}); err != nil {
		t.Error(err)
	}

	if got := connect(" "+c.URL+"/ ", forgejoToken+` \n`); got != nothingWrong {
		t.Fatal(got)
	}
	if got := c.setup(); !strings.Contains(got, `"forgejo":{"account":"me"`) {
		t.Errorf("not connected: %s", got)
	}
	token := c.Path(".config", "qbs", "forgejo-token")
	if got := c.Read(".config", "qbs", "forgejo-token"); got != forgejoToken+"\n" {
		t.Errorf("the token's file holds %q", got)
	}
	t.Run("the token's file is the user's to read", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no permission bits that say who may read a file")
		}
		if info, err := os.Stat(token); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("the token's file: %v, %v", info, err)
		}
	})
	if got := gitSays(t, c.Home, "config", "--global", "--get-all", "forgejo.url"); got != c.URL {
		t.Errorf("forgejo.url = %q", got)
	}

	// Git cannot write its settings now.
	c.write("", ".gitconfig.lock")
	if got := connect(c.URL, forgejoToken); got != nothingWrong {
		t.Errorf("a new token for the same Forgejo: %s", got)
	}
	second := other(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"login":"you"}`)) })
	if got := connect(second, "the-second"); !strings.Contains(got, "error") {
		t.Errorf("an address that cannot be kept: %s", got)
	}
	if _, err := os.Stat(token); err == nil {
		t.Errorf("a token is kept beside an address it is not for: %s", c.Read(".config", "qbs", "forgejo-token"))
	}
	if err := os.Remove(c.Path(".gitconfig.lock")); err != nil {
		t.Fatal(err)
	}

	if got := connect(c.URL, forgejoToken); got != nothingWrong {
		t.Fatal(got)
	}
	c.Asked = nil
	for range 2 {
		if got := c.change("disconnect-forgejo", "{}"); got != nothingWrong {
			t.Errorf("disconnect: %s", got)
		}
	}
	if _, err := os.Stat(token); err == nil || len(c.Asked) > 0 {
		t.Errorf("the token is still there, or Forgejo was asked %v", c.Asked)
	}
	if got := c.setup(); !strings.Contains(got, `"forgejo":{"account":"","problem":"Forgejo is not connected.","broken":false,"newToken":false,"address":"`+c.URL+`",`) {
		t.Errorf("after disconnecting: %s", got)
	}
}

// signIn asks a server for a code to type on GitHub, and returns what it says, line by
// line, and how to stop listening.
func (c *computer) signIn(url string) (*bufio.Scanner, func()) {
	c.T.Helper()
	ctx, stop := context.WithCancel(context.Background())
	c.T.Cleanup(stop)
	req, err := http.NewRequestWithContext(ctx, "POST", url+"/api/setup/github", strings.NewReader("{}"))
	if err != nil {
		c.T.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.T.Fatal(err)
	}
	c.T.Cleanup(func() { res.Body.Close() })
	return bufio.NewScanner(res.Body), stop
}

func (c *computer) hears(said *bufio.Scanner, want string) {
	c.T.Helper()
	if said.Scan(); !strings.Contains(said.Text(), want) {
		c.T.Errorf("it said %q, want %q", said.Text(), want)
	}
}

// waiting returns how many gh wait for the user, once that is want or it takes too long.
func (c *computer) waiting(want int) int {
	left := 0
	machine.Until(func() bool {
		left = 0
		ids, _ := os.ReadFile(c.Path("github", "waiting"))
		for _, id := range strings.Fields(string(ids)) {
			pid, _ := strconv.Atoi(id)
			if machine.Running(pid) {
				left++
			}
		}
		return left == want
	})
	return left
}

func TestSetupConnectsGitHub(t *testing.T) {
	c := newComputer(t)
	c.write("", "github", "signed-out")
	const none = `"github":{"account":"","problem":"GitHub is not connected.","broken":false,`
	if got := c.setup(); !strings.Contains(got, none) {
		t.Errorf("not signed in: %s", got)
	}
	server := httptest.NewServer(c.Page)
	defer server.Close()

	// ask connects without waiting for an answer, and returns how to give up.
	ask := func(url string, pass ...*http.Cookie) func() {
		ctx, giveUp := context.WithCancel(t.Context())
		req, _ := http.NewRequestWithContext(ctx, "POST", url+"/api/setup/github", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		for _, cookie := range pass {
			req.AddCookie(cookie)
		}
		go func() { _, _ = http.DefaultClient.Do(req) }()
		return giveUp
	}
	// GitHub has not even sent a code yet.
	c.write("", "github", "slow-code")
	giveUp := ask(server.URL)
	if left := c.waiting(1); left != 1 {
		t.Errorf("%d gh ask for a code", left)
	}
	giveUp()
	if left := c.waiting(0); left != 0 {
		t.Errorf("%d gh ask for a code nobody waits for", left)
	}
	if err := os.Remove(c.Path("github", "slow-code")); err != nil {
		t.Fatal(err)
	}

	const code = `{"code":"4F7C-21AB"}`
	said, leave := c.signIn(server.URL)
	c.hears(said, code)
	if got := c.change("code", `{"code":"server"}`); got != nothingWrong || c.waiting(1) != 1 {
		t.Errorf("while it waits, another change says %s", got)
	}
	leave()
	if left := c.waiting(0); left != 0 {
		t.Errorf("%d gh wait after the page went away", left)
	}

	for answer, want := range map[string]string{
		"failed to authenticate via web browser: context deadline exceeded":                                                          "ran out",
		"failed to authenticate via web browser: The device_code has expired. (expired_token)":                                       "ran out",
		"failed to authenticate via web browser: The authorization request was denied. (access_denied)":                              "did not allow it",
		`failed to authenticate via web browser: Post "https://github.com/login/oauth/access_token": dial tcp: connection timed out`: "does not answer",
		"To have GitHub CLI store credentials instead, first clear the value from the environment.":                                  "gh says: To have",
	} {
		said, _ := c.signIn(server.URL)
		c.hears(said, code)
		c.tell(answer, "answer")
		c.hears(said, want)
	}
	if got := c.setup(); !strings.Contains(got, none) {
		t.Errorf("after a sign-in that failed: %s", got)
	}

	first, _ := c.signIn(server.URL)
	c.hears(first, code)
	second, _ := c.signIn(server.URL)
	c.hears(second, code)
	c.hears(first, "Another code")
	if left := c.waiting(1); left != 1 {
		t.Errorf("%d gh wait after starting twice", left)
	}
	c.write("", "github", "answer")
	c.hears(second, `{"refusal":""}`)
	if got := c.setup(); !strings.Contains(got, `"github":{"account":"octo"`) {
		t.Errorf("not connected: %s", got)
	}

	if got := c.change("disconnect-github", "{}"); got != nothingWrong {
		t.Fatal(got)
	}
	if got := c.setup(); !strings.Contains(got, none) {
		t.Errorf("after disconnecting: %s", got)
	}
	if steps, _ := c.Create(`{"name":"box","about":"A box.","code":"server","copy":true}`); steps[len(steps)-1] != "github failed" {
		t.Errorf("a new project used GitHub all the same: %v", steps)
	}
	if out, err := exec.Command("gh", "api", "user").Output(); err != nil || string(out) != "octo\n" {
		t.Errorf("other programs lost their sign-in: %s, %v", out, err)
	}
	c.write("api user", "github", "fail")
	busy, _ := c.signIn(server.URL)
	c.hears(busy, "Check again later.")
	if err := os.Remove(c.Path("github", "fail")); err != nil {
		t.Fatal(err)
	}
	// The user gives up while GitHub is asked who they are. An app of its own is asked,
	// so that stopping it shows when it has finished with that.
	c.write("", "github", "slow")
	other := startServing(t, program, c.Path("repos"))
	pass, err := other.pass()
	if err != nil {
		t.Fatal(err)
	}
	giveUp = ask("http://"+other.Address, pass)
	if left := c.waiting(1); left != 1 {
		t.Errorf("%d gh ask who the user is", left)
	}
	giveUp()
	time.Sleep(100 * time.Millisecond) // for the server to notice
	if err := os.Remove(c.Path("github", "slow")); err != nil {
		t.Fatal(err)
	}
	other.stop(t) // it ends only after the answer nobody hears
	if got := c.setup(); !strings.Contains(got, none) {
		t.Errorf("it connected after the user gave up: %s", got)
	}
	again, _ := c.signIn(server.URL)
	c.hears(again, `{"refusal":""}`)
	if got := c.setup(); !strings.Contains(got, `"github":{"account":"octo"`) {
		t.Errorf("not connected again: %s", got)
	}

	c.write("", "github", "expired")
	if got := c.setup(); !strings.Contains(got, `no longer accepts the sign-in. Sign in again.","broken":true,"newToken":true`) {
		t.Errorf("a sign-in that ended: %s", got)
	}
}

// Others may be able to write in the folder the user chose for notes.
func TestNewProjectWritesOnlyInItsNotes(t *testing.T) {
	c := newComputer(t)
	c.write("mine", "precious")
	if err := os.Mkdir(c.Path("vault", "box"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(c.Path("precious"), c.Path("vault", "box", "project.md")); err != nil {
		t.Fatal(err)
	}
	if steps, _ := c.Create(`{"name":"box","about":"A box.","code":"here"}`); len(steps) != 1 || steps[0] != "home failed" {
		t.Errorf("got %v", steps)
	}
	if got := c.Read("precious"); got != "mine" {
		t.Errorf("a link in the notes led it to write %q", got)
	}
}

// onSetup opens it, which the first start is in the way of for someone new.
const onSetup = `f.src = '/?page=setup'; await new Promise(r => { f.onload = r; }); `

func TestSetupScreenForSomeoneNew(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('#attention') && $('#code-github'));
		check('GitHub is suggested', $('#code-github').checked);
		check('it asks for a name', $('#edit [name=name]') && !$('#cancel'));
		const missing = $('.do [aria-label="Needs attention"]').parentElement;
		check('it says what is missing', missing.textContent.includes('Needs your name') && missing.offsetHeight < 60);
		type($('#edit [name=name]'), 'Sam <b>');
		type($('#edit [name=email]'), 'sam@example.com');

		$('#code-here').click();
		check('nothing to connect', !$('#setup').textContent.includes('What to connect'));
		check('what was typed stays', $('#edit [name=name]').value === 'Sam <b>');
		$('#code-server').click();
		await until('both hosts', () => $('#setup').textContent.includes('Forgejo is not connected') && $('#setup').textContent.includes('Optional. Without it'));
		check('nothing is broken', $('#attention').hidden);
		check('it says how to get a Forgejo', $('.do').textContent.includes('No Forgejo yet?'));

		const save = () => $('#edit .btn.primary').click();
		save();
		await until('a refusal', () => $('#edit [role=alert]').textContent.includes('without < or >'));
		check('it goes back to the field', f.contentDocument.activeElement === $('#edit [name=name]'));
		type($('#edit [name=name]'), 'Sam Rivers');
		save();
		await until('the name', () => !$('#edit') && $('#setup').textContent.includes('Sam Rivers, sam@example.com'));
		check('projects can be made', $$('.do [aria-label=Ready]').length === 2);

		$('#change-notes').click();
		check('the folder is there to change', $('#edit [name=folder]').value === '~/qbs-notes');
		$('#cancel').click();
		check('cancel closes it', !$('#edit') && f.contentDocument.activeElement === $('#change-notes'));
		$('#change-notes').click();
		type($('#edit [name=folder]'), '~/notes');
		save();
		await until('the folder', () => !$('#edit') && $('#setup').textContent.includes('~/notes'));

		$('[data-set=project][data-value=""]').click();
		await until('Home', () => $('.projects'));
		f.contentWindow.location.reload();
		await wait(50);
		await until('Home again', () => $('.projects') && $('#attention'));
		await wait(500);
		check('nobody who was in Setup is led through a first start', !$('#setup') && !$('#first-page'));`, func() http.Handler {
		c = newComputer(t)
		c.isNew()
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	notes, err := json.Marshal(c.Path("notes")) // as it stands in the file
	if err != nil {
		t.Fatal(err)
	}
	if settings := c.Read(".config", "qbs", "settings.json"); !strings.Contains(settings, `"code": "server"`) || !strings.Contains(settings, string(notes)) {
		t.Errorf("settings = %s", settings)
	}
}

func TestSetupScreenForSomeoneNamedElsewhere(t *testing.T) {
	wrong := browser.Play(t, `
		await until('the list', () => $('#attention'));
		$('[data-to=setup]').click();
		await until('the form', () => $('#edit [name=name]'));
		await f.contentWindow.fetch('/api/setup/author', { method:'POST', headers:{ 'content-type':'application/json' }, body:'{"name":"Sam","email":"sam@example.com"}' });
		$('#check').click();
		await until('the form to go', () => !$('#edit') && $('#setup').textContent.includes('Sam, sam@example.com'));`, func() http.Handler {
		c := newComputer(t)
		c.isNew()
		if err := os.MkdirAll(c.Path("repos", "one", ".backlog", "items"), 0o755); err != nil {
			t.Fatal(err)
		}
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestSetupScreenConnectsForgejo(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('#code-server'));
		$('#code-server').click();
		const says = text => () => $('#setup').textContent.includes(text), kept = () => f.contentDocument.documentElement.outerHTML.includes('s3cret');
		await until('the one here', says('Found one on this computer'));
		check('nobody needs to get one', !$('.do').textContent.includes('No Forgejo yet?'));
		$('#change-forgejo').click();
		const address = $('#edit-address').value;
		check('it is filled in', address.startsWith('http://127.0.0.1:') && $('#found').textContent.includes('Forgejo 17.0.2'));
		const opened = []; f.contentWindow.open = (...to) => opened.push(to.join(' '));
		type($('#edit-address'), 'git');
		check('another address is not the one found', $('#found').hidden);
		$('#token-page').click();
		check('it asks where Forgejo is', !opened.length && $('#edit [role=alert]').textContent.includes('first') && f.contentDocument.activeElement === $('#edit-address'));
		type($('#edit-address'), address);
		check('the one found again', !$('#found').hidden);
		$('#token-page').click();
		check('it opens the page filled in', opened.length === 1 && opened[0].startsWith(address + '/user/settings/applications/tokens/new?name=qbs&') && opened[0].includes('scope=write:repository&scope=write:user'));
		check('the token comes next', f.contentDocument.activeElement === $('#edit-token'));

		const connect = () => $('#edit .btn.primary').click();
		type($('#edit-token'), 's3cret');
		connect();
		await until('a refusal', () => $('#edit [role=alert]').textContent.includes('does not accept this token'));
		check('the token can be corrected', $('#edit-token').value === 's3cret' && f.contentDocument.activeElement === $('#edit-token'));
		f.contentWindow.dispatchEvent(new Event('focus'));
		await wait(300);
		check('coming back leaves it', $('#edit-token').value === 's3cret');
		check('the token is nowhere in the page', !kept());
		type($('#edit-token'), '`+forgejoToken+`');
		connect();
		// The page says so as soon as one of its questions is answered, and closes the form after all.
		await until('the connection', () => says('Connected as me, at ' + address)() && !$('#edit'));
		check('the token is gone with the form', !kept());
		check('new projects can use it', $('.do').textContent.includes('Private, under me'));

		const disconnect = $('#change-disconnect-forgejo');
		check('the next button has the focus', f.contentDocument.activeElement === disconnect);
		disconnect.click();
		check('it asks first', $('#edit').textContent.includes('deletes the saved token') && f.contentDocument.activeElement === $('#cancel'));
		$('#cancel').click();
		check('it is still connected', !$('#edit') && says('Connected as me')());
		$('#change-disconnect-forgejo').click();
		$('#edit .btn.primary').click();
		await until('no connection', () => $('#change-forgejo'));
		check('nothing is broken', $('#attention').hidden && says('Found one on this computer')());`, func() http.Handler {
		c = newComputer(t)
		c.isNew()
		c.Version = "17.0.2"
		c.write("[user]\n\tname = me\n\temail = me@example.com\n", ".gitconfig")
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

// tell writes content to the file named at in the pretend GitHub. It is renamed into place:
// the stand-in takes an empty answer for a yes, so it must not see one still being written.
func (c *computer) tell(content, at string) {
	c.T.Helper()
	c.write(content, "github", "said")
	if err := os.Rename(c.Path("github", "said"), c.Path("github", at)); err != nil {
		c.T.Error(err)
	}
}

// answers serves c's page, and lets its script be GitHub: what it sends to /answer is
// written to the file named at in the pretend GitHub.
func (c *computer) answers() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/answer" {
			c.tell(r.FormValue("text"), r.FormValue("at"))
			return
		}
		c.Page.ServeHTTP(w, r)
	})
}

func TestSetupScreenConnectsGitHub(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('#change-github'));
		const says = text => () => $('#setup').textContent.includes(text), answer = text => fetch('/answer?at=answer&text=' + encodeURIComponent(text));
		const has = id => () => f.contentDocument.activeElement === $(id), code = () => until('the code', () => $('.code')?.textContent === '4F7C-21AB');
		$('#change-github').click();
		await code();
		check('it says where the code goes', says('github.com/login/device')() && has('#open-github')());
		const opened = [], copied = []; f.contentWindow.open = to => opened.push(to);
		Object.defineProperty(f.contentWindow.navigator, 'clipboard', { value:{ writeText: async text => { copied.push(text); throw new Error('not allowed'); } } });
		$('#open-github').click();
		await until('the page', () => opened.length);
		check('it copies the code and opens GitHub', copied[0] === '4F7C-21AB' && opened[0] === 'https://github.com/login/device');
		f.contentWindow.dispatchEvent(new Event('focus'));
		$('#code-server').click();
		await until('both hosts', says('Forgejo is not connected'));
		check('the code stays', $('.code'));
		$('#cancel').click();
		check('cancel closes it', !$('#edit') && has('#change-github')());
		$('#change-github').click();
		await code();
		$('#code-here').click();
		await until('no code for who needs no GitHub', () => !$('#edit'));
		$('#code-server').click();
		await until('the button again', () => $('#change-github') && !$('.code'));

		$('#change-github').click();
		await code();
		await answer('failed to authenticate via web browser: context deadline exceeded');
		await until('that it ran out', () => $('#edit [role=alert]')?.textContent.includes('ran out'));
		check('it offers a new one', !$('.code') && $('#again').textContent === 'Get a new code' && has('#again')());
		$('#again').click();
		await code();
		await answer('');
		await until('the connection', says('Connected as octo'));
		await until('the next button', has('#change-disconnect-github'));
		check('the code is gone', !$('#edit'));
		await until('the page to be itself', () => $('.do').textContent.includes('Needs Forgejo'));

		$('#change-disconnect-github').click();
		check('it asks first', $('#edit').textContent.includes('You stay signed in to gh') && has('#cancel')());
		$('#edit .btn.primary').click();
		await until('no connection', () => $('#change-github'));
		check('nothing is broken', $('#attention').hidden && !says('octo')());
		$('#change-github').click();
		await until('it back, without a code', says('Connected as octo'));`, func() http.Handler {
		c = newComputer(t)
		for _, name := range []string{".config", "vault"} {
			if err := os.RemoveAll(c.Path(name)); err != nil {
				t.Fatal(err)
			}
		}
		c.Version = ""
		c.write("[user]\n\tname = me\n\temail = me@example.com\n", ".gitconfig")
		c.write("", "github", "signed-out")
		return c.answers()
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	if left := c.waiting(0); left != 0 {
		t.Errorf("%d gh still wait", left)
	}
}

// Signing in ends while the page cannot yet use what it looks up then: it must wait for what
// comes after, or it offers to connect again and loses where the keyboard was.
func TestSetupScreenWaitsForTheNewestLook(t *testing.T) {
	for name, meanwhile := range map[string]struct{ before, after string }{
		// The page looks again whenever the user comes back to it, as they do from GitHub.
		"a newer look overtakes": {
			before: `const looks = [];
				hold = async to => to === '/api/setup' && await new Promise(arrive => looks.push(arrive));
				await fetch('/answer?at=answer');
				await until('the look after signing in', () => looks.length === 1);
				f.contentWindow.dispatchEvent(new Event('focus'));
				await until('a newer look', () => looks.length === 2);
				looks[0]();`,
			after: `looks[1]();`,
		},
		"a choice is on its way": {
			before: `let send, looked = 0;
				const sent = new Promise(go => { send = go; });
				hold = async to => { if (to === '/api/setup/code') await sent; if (to === '/api/setup') looked++; };
				$('#code-github').click();
				await fetch('/answer?at=answer');
				await until('the look after signing in', () => looked);`,
			after: `send();`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			wrong := browser.Play(t, `
				`+onSetup+`await until('Setup', () => $('#change-github'));
				// hold keeps a request back, or its answer, so that the test says what arrives when.
				// pending counts those on their way, leaving out the sign-in, which lasts.
				let hold = async () => {}, pending = 0;
				const real = f.contentWindow.fetch;
				f.contentWindow.fetch = async (to, how) => {
					if (to === '/api/setup/code') await hold(to);
					const counted = to !== '/api/setup/github';
					pending += counted;
					const res = await real.call(f.contentWindow, to, how);
					pending -= counted;
					if (to === '/api/setup') await hold(to);
					return res;
				};
				$('#change-github').click();
				await until('the code', () => $('.code'));
				// Opening the form has the page look again, and that look is not to be held.
				await until('a quiet page', () => !pending);
				`+meanwhile.before+`
				// The page shows what came of signing in once the rest it asked for is in too.
				await until('the rest it asked for', () => !pending);
				for (let i = 0; i < 10; i++) await fetch('/tick');
				check('it does not offer to connect again', !$('#change-github'));
				`+meanwhile.after+`
				const next = () => $('#change-disconnect-github');
				await until('the next button', () => next() && f.contentDocument.activeElement === next());`, func() http.Handler {
				c := newComputer(t)
				c.write("", "github", "signed-out")
				return c.answers()
			})
			if wrong != "" {
				t.Error("wrong:", wrong)
			}
		})
	}
}

func TestSetupScreenKeepsTheLastAnswer(t *testing.T) {
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('#code-github'));
		// The second answer is still on its way when the first one has been kept.
		const real = f.contentWindow.fetch;
		let send, seen = 0, kept = 0;
		const held = new Promise(r => { send = r; });
		f.contentWindow.fetch = async (to, how) => {
			if (how?.body === '{"code":"server"}') await held;
			if (how?.body === '{"code":"github"}') for (let i = 0; i < 5; i++) await fetch('/tick');
			const res = await real.call(f.contentWindow, to, how);
			if (to === '/api/setup') seen++;
			if (to === '/api/setup/code') kept++;
			return res;
		};
		$('#code-here').click();
		$('#code-server').click();
		await until('the first to be kept', () => kept);
		f.contentWindow.dispatchEvent(new Event('focus'));
		await until('a look at what is kept now', () => seen);
		for (let i = 0; i < 5; i++) await fetch('/tick');
		check('the first answer does not come back', $('#code-server').checked);
		const before = seen;
		send();
		await until('the second to be kept, and looked at', () => kept > 1 && seen > before);
		check('the second one stays', $('#code-server').checked);

		// An answer that is slow to leave does not arrive after the next one.
		$('#code-github').click();
		$('#code-here').click();
		await until('both to be kept', () => kept === 4);
		for (let i = 0; i < 10; i++) await fetch('/tick');
		check('the last one is what was kept', $('#code-here').checked);`, func() http.Handler {
		c := newComputer(t)
		c.isNew()
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestSetupScreenWithABrokenGitHub(t *testing.T) {
	wrong := browser.Play(t, `
		await until('the list', () => $('#attention'));
		$('[data-to=setup]').click();
		await until('both', () => $('#setup').textContent.includes('Connected as octo'));
		const under = () => $('.do p').textContent;
		check('it says that disconnecting is safe', under().includes('Disconnecting changes nothing on Forgejo or GitHub.'));
		await fetch('/answer?at=expired');
		$('#check').click();
		await until('the triangle', () => !$('#attention').hidden);
		check('it says what to do', $('#change-github').textContent === 'Sign in again' && $('#change-disconnect-github') && $('.do').textContent.includes('Waits for GitHub'));
		check('it says what is safe', under().includes('Your projects and their code are not affected.') && !under().includes('Disconnecting'));
		$('#change-github').click();
		await until('the code', () => $('.code'));
		await fetch('/answer?at=answer');
		await until('it works again', () => $('#attention').hidden && $('#setup').textContent.includes('Connected as octo'));

		await fetch('/answer?at=offline');
		// A press does nothing while the last check is still looking.
		await until('the last check to be done', () => !$('#check').disabled);
		$('#check').click();
		await until('no answer', () => $('#setup').textContent.includes('GitHub does not answer'));
		check('a sign-in would not help', !$('#change-github') && $('#change-disconnect-github'));`, func() http.Handler {
		c := newComputer(t)
		if err := os.MkdirAll(c.Path("repos", "one", ".backlog", "items"), 0o755); err != nil {
			t.Fatal(err)
		}
		return c.answers()
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestSetupScreenWithoutGitHubsProgram(t *testing.T) {
	name, command := installer()
	where := "Linux (WSL)"
	if runtime.GOOS == "windows" {
		where = "PowerShell"
	}
	wrong := browser.Play(t, `
		await until('the command', () => $('.command'));
		check('it is the one for this computer', $('.command').textContent === '`+command+`' && $('[data-copy="`+command+`"]'));
		check('it says where to run it', $('.command').closest('.edit').textContent.includes('`+where+`'));
		check('there is nothing to connect yet', !$('#change-github') && $('#attention').hidden);`, func() http.Handler {
		c := newComputer(t)
		c.isNew()
		c.has(name)
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

// Whoever disconnects from a Forgejo elsewhere keeps its address. The row may not offer the
// one on this computer then, since the form would send its token to the other.
func TestSetupScreenWithAForgejoElsewhere(t *testing.T) {
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('#change-forgejo'));
		check('the one here is not offered', !$('#setup').textContent.includes('Found one') && $('#setup').textContent.includes('Forgejo is not connected.') && !$('#change-forgejo').matches('.primary'));
		$('#change-forgejo').click();
		check('the form has the other address', $('#edit-address').value === 'https://git.example.com' && $('#found').hidden);`, func() http.Handler {
		c := newComputer(t)
		c.isNew()
		c.Version = "17.0.2"
		c.write("[user]\n\tname = me\n\temail = me@example.com\n[forgejo]\n\turl = https://git.example.com\n", ".gitconfig")
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestSetupScreenWithABrokenConnection(t *testing.T) {
	wrong := browser.Play(t, `
		await until('the triangle', () => $('#attention') && !$('#attention').hidden);
		check('someone with projects is not greeted', !$('#setup'));
		$('[data-to=setup]').click();
		await until('the row', () => $('#setup').textContent.includes('no longer accepts the saved token'));
		check('it offers a new token', $('#change-forgejo').textContent === 'Make a new one' && $('#change-disconnect-forgejo'));
		check('it is an ordinary page', $('h1').textContent === 'Setup' && $('#check'));
		check('what helps is said once, and the copy waits for it', $('.do').textContent.split('Needs a new token').length === 2 && $('.do').textContent.split('Waits for Forgejo').length === 2);
		check('notes are backed up', $('.do').textContent.includes('By your own script'));
		$('#code-here').click();
		check('what is not needed is no problem', $('#attention').hidden);
		$('#new').click();
		await until('the question', () => !$('#create').disabled);
		check('New project follows the answer', $('#code').value === 'here');
		$('#code').value = 'server';
		$('#code').dispatchEvent(new f.contentWindow.Event('input', { bubbles: true }));
		check('it says why Forgejo cannot be used', $('#code-note .bad').textContent.includes('no longer accepts') && $('#create').disabled);`, func() http.Handler {
		c := newComputer(t)
		c.savesNotes()
		c.Fail["GET /api/v1/user"] = http.StatusUnauthorized
		if err := os.MkdirAll(c.Path("repos", "one", ".backlog", "items"), 0o755); err != nil {
			t.Fatal(err)
		}
		c.write("---\ntitle: One\nstatus: open\n---\n", "repos", "one", ".backlog", "items", "001-one.md")
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}
