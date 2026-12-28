package main

import (
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/apourman/qbs/qbs/tests/browser"
)

// savesNotes gives c the note that an automatic save of its notes leaves.
func (c *computer) savesNotes() {
	c.t.Helper()
	c.write("**No problems.**\n", "vault", "Saving status.md")
}

func (c *computer) write(content string, parts ...string) {
	c.t.Helper()
	if err := os.WriteFile(c.path(parts...), []byte(content), 0o600); err != nil {
		c.t.Fatal(err)
	}
}

// isNew takes away what someone who starts with qbs does not have yet.
func (c *computer) isNew() {
	c.t.Helper()
	for _, name := range []string{"vault", ".config", ".gitconfig", "bin/gh"} {
		if err := os.RemoveAll(c.path(name)); err != nil {
			c.t.Fatal(err)
		}
	}
	// Git must still be found, and the gh of whoever runs the test must not.
	git, err := exec.LookPath("git")
	if err == nil {
		err = os.Symlink(git, c.path("bin", "git"))
	}
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Setenv("PATH", c.path("bin"))
}

func (c *computer) setup() string {
	c.t.Helper()
	said := request(c.page, "GET", "http://localhost/api/setup", "").Body.String()
	if strings.Contains(said, forgejoToken) {
		c.t.Errorf("the page was sent the token: %s", said)
	}
	return strings.TrimSpace(said)
}

func TestSetupShowsWhatThisComputerHas(t *testing.T) {
	c := newComputer(t)
	if got, want := c.setup(), `{"folder":"~/repos","notes":"~/vault","notesNew":false,"code":"server","chosen":false,`+
		`"forgejo":{"account":"me","problem":"","broken":false,"address":"`+c.url+`"},"github":{"account":"octo","problem":"","broken":false,"address":""},`+
		`"author":{"name":"me","email":"me@example.com"},"gitProblem":"","settingsProblem":""}`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	c.fail["GET /api/v1/user"] = http.StatusUnauthorized
	c.write("api user", "github", "fail")
	if got := c.setup(); strings.Count(got, `"broken":true`) != 2 || !strings.Contains(got, "Make a new one there") {
		t.Errorf("connections that no longer work: %s", got)
	}

	c.isNew()
	got := c.setup()
	for _, want := range []string{`"notes":"~/qbs-notes","notesNew":true,"code":"github"`, "gh, is not installed", `"author":{"name":"","email":""},"gitProblem":""`} {
		if !strings.Contains(got, want) {
			t.Errorf("someone new: no %s in %s", want, got)
		}
	}
	if strings.Contains(got, `"broken":true`) {
		t.Errorf("what was never connected counts as broken: %s", got)
	}
	t.Setenv("PATH", c.home)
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
	change := func(what, body string) string {
		t.Helper()
		return strings.TrimSpace(request(c.page, "POST", "http://localhost/api/setup/"+what, body).Body.String())
	}
	const done = `{"refusal":""}`
	for _, step := range [][3]string{
		{"code", `{"code":"here"}`, done},
		{"code", `{"code":"moon"}`, "Choose GitHub"},
		{"author", `{"name":" --unset ","email":"sam@example.com"}`, done},
		{"author", `{"name":"Sam","email":"sam"}`, "Write an email"},
		{"notes", `{"folder":" ~/new/notes/ "}`, done},
		{"notes", `{"folder":"notes"}`, "Write the whole path"},
		{"notes", `{"folder":"~/repos"}`, "Your code folders"},
		{"notes", `{"folder":"~/file"}`, "is a file"},
		{"notes", `[]`, "not a change"},
	} {
		if got := change(step[0], step[1]); !strings.Contains(got, step[2]) {
			t.Errorf("%s %s = %s, want %s", step[0], step[1], got, step[2])
		}
	}
	got := c.setup()
	for _, want := range []string{`"notes":"~/new/notes","notesNew":false,"code":"here","chosen":true`, `"author":{"name":"--unset","email":"sam@example.com"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	if info, err := os.Stat(c.path(".config", "qbs", "settings.json")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("others can read the settings: %v, %v", info, err)
	}
	if left, _ := os.ReadDir(c.path("new", "notes")); len(left) > 0 {
		t.Errorf("trying the folder left %v", left)
	}

	c.create(`{"name":"box","about":"A box."}`)
	if to, _ := os.Readlink(c.path("repos", "box", ".specs")); to != c.path("new", "notes", "box", "specs") {
		t.Errorf("a new project's notes are in %q", to)
	}
	if got := gitSays(t, c.path("repos", "box"), "log", "--format=%an %ae"); got != "--unset sam@example.com" {
		t.Errorf("its first commit is by %s", got)
	}

	for _, damaged := range []string{`{"code":"moon"}`, `{"notes":"~/notes"}`, `{"code":`} {
		c.write(damaged, ".config", "qbs", "settings.json")
		if got := c.setup(); !strings.Contains(got, "Correct or delete") || !strings.Contains(got, `{"folder":"~/repos","notes":"","notesNew":false,"code":"github"`) {
			t.Errorf("%s: %s", damaged, got)
		}
	}
	if got := change("code", `{"code":"server"}`); !strings.Contains(got, "Correct or delete") || c.read(".config", "qbs", "settings.json") != `{"code":` {
		t.Errorf("it wrote over a damaged file: %s", got)
	}
}

// Others may be able to write in the folder the user chose for notes.
func TestNewProjectWritesOnlyInItsNotes(t *testing.T) {
	c := newComputer(t)
	c.write("mine", "precious")
	if err := os.Mkdir(c.path("vault", "box"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(c.path("precious"), c.path("vault", "box", "project.md")); err != nil {
		t.Fatal(err)
	}
	if steps, _ := c.create(`{"name":"box","about":"A box."}`); len(steps) != 1 || steps[0] != "home failed" {
		t.Errorf("got %v", steps)
	}
	if got := c.read("precious"); got != "mine" {
		t.Errorf("a link in the notes led it to write %q", got)
	}
}

func TestSetupScreenForSomeoneNew(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, `
		await until('Setup by itself', () => $('h1').textContent === 'Set up qbs');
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
		await until('both hosts', () => $('#setup').textContent.includes('Forgejo is not set up') && $('#setup').textContent.includes('Optional. Without it'));
		check('nothing is broken', $('#attention').hidden);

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

		$('#done').click();
		await until('Home', () => $('.projects'));
		f.contentWindow.location.reload();
		await wait(50);
		await until('Home again', () => $('.projects') && $('#attention'));
		await wait(500);
		check('it opens by itself only once', !$('#setup'));`, func() http.Handler {
		c = newComputer(t)
		c.isNew()
		return c.page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	if settings := c.read(".config", "qbs", "settings.json"); !strings.Contains(settings, `"code": "server"`) || !strings.Contains(settings, c.path("notes")) {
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
		if err := os.MkdirAll(c.path("repos", "one", ".backlog", "items"), 0o755); err != nil {
			t.Fatal(err)
		}
		return c.page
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
		check('it is an ordinary page', $('h1').textContent === 'Setup' && $('#check'));
		check('the copy waits for it', $('.do').textContent.includes('Waits for Forgejo'));
		check('notes are backed up', $('.do').textContent.includes('By your own script'));
		$('#code-here').click();
		check('what is not needed is no problem', $('#attention').hidden);
		$('#new').click();
		await until('the switches', () => !$('#create').disabled);
		check('New project follows the answer', !$('[name=forgejo]').checked && !$('[name=github]').checked);
		check('it says why Forgejo cannot be used', $('[data-hint=forgejo]').textContent.includes('no longer accepts'));`, func() http.Handler {
		c := newComputer(t)
		c.savesNotes()
		c.fail["GET /api/v1/user"] = http.StatusUnauthorized
		if err := os.MkdirAll(c.path("repos", "one", ".backlog", "items"), 0o755); err != nil {
			t.Fatal(err)
		}
		c.write("---\ntitle: One\nstatus: open\n---\n", "repos", "one", ".backlog", "items", "001-one.md")
		return c.page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}
