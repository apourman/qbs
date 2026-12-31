package qbs_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// broken is what GitHub still has of a computer that is gone: a project with its notes, the notes
// of one whose code had no copy, and a note of none. It is a folder for the stand-in.
func broken(t *testing.T) (github string) {
	github = t.TempDir()
	if !t.Run("the computer that is gone", func(t *testing.T) {
		c := newComputer(t)
		if err := os.Remove(c.Path(".config", "qbs", "saving.json")); err != nil {
			t.Fatal(err)
		}
		if steps, _ := c.Create(recipeBox); strings.Join(steps, ", ") != allDone {
			t.Fatal(steps)
		}
		code := c.Path("repos", "recipe-box")
		machine.Git(t, code, "branch", "idea")
		machine.Git(t, code, "tag", "v1")
		// A tag that no branch reaches, as one on a branch that was squashed.
		machine.Git(t, code, "tag", "v0", gitSays(t, code, "commit-tree", "-m", "alone", "HEAD^{tree}"))
		machine.Git(t, code, "push", "-q", filepath.Join(c.GitHub, "octo", "recipe-box"), "idea", "v1", "v0")
		c.put("vault/recipe-box/research/oven.md", "# Oven\n\nBakes at 220.\n")
		c.put("vault/recipe-box/research/router.md", "# Router\n\nPassword: hunter2!\n")
		c.put("vault/recipe-box/memory/MEMORY.md", "- They like bread\n")
		c.put("repos/Garden/.research/beds.md", "# Beds\n\nTwo of them.\n")
		c.put("vault/Loose notes/idea.md", "# Idea\n\nA thought.\n")
		if refused := c.asks("on", `{"place":"github","repository":"my-notes","online":{"recipe-box":true,"Garden":true,":notes":true}}`); refused != "" {
			t.Fatal(refused)
		}
		c.asks("now", "{}")
		c.put("vault/recipe-box/research/oven.md", "# Oven\n\nBakes at 230.\n")
		c.asks("now", "{}")
		if at := c.savedNotes().Places[1]; at.Problem != "" || at.Saved == nil {
			t.Fatalf("on GitHub: %+v", at)
		}
		if err := os.CopyFS(filepath.Join(github, "octo"), os.DirFS(filepath.Join(c.GitHub, "octo"))); err != nil {
			t.Fatal(err)
		}
	}) {
		t.FailNow()
	}
	return github
}

// moved is a computer that has nothing yet but the GitHub of the one that is gone.
func moved(t *testing.T, github string) *computer {
	c := newComputer(t)
	if err := os.CopyFS(filepath.Join(c.GitHub, "octo"), os.DirFS(filepath.Join(github, "octo"))); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAnotherComputerGetsProjectsAndNotesBack(t *testing.T) {
	browser.Find(t)
	github := broken(t)
	var c *computer
	wrong := browser.Play(t, `
		(await until('the way there', () => $('#bring'))).click();
		(await until('the link', () => $('[data-page=back]'))).click();
		(await until('the button', () => $('#back-look'))).click();
		const text = () => $('#back-page').textContent;
		await until('that it finds no notes yet', () => $('#back-repository') && text().includes('There is none of this name'));
		type($('#back-repository'), 'my-notes');
		$('#back-look').click();
		await until('the notes', () => text().includes('Found octo/my-notes.'));
		const row = name => $$('#back-form .r').find(r => r.querySelector('.t').textContent === name);
		check('the project', row('recipe-box').textContent.includes('Code on GitHub, notes saved'));
		check('the one without code', row('Garden').textContent.includes('found no copy of its code, so it gets an empty code folder'));
		check('the notes of none', row('Your notes').textContent.includes('Notes saved'));
		check('all but the one without code are ticked', $$('[name=back]').length === 3 && $$('[name=back]').filter(b => b.checked).length === 2);
		row('Garden').querySelector('input').click();
		check('it does not offer the notes as a project', !row('my-notes'));
		$('#back-go').click();
		await until('all of it', () => $$('#back-form .r').length === 0 || $$('#back-form .r').every(r => r.textContent.includes('It is here')));
		await until('what is next', () => text().includes('Let only one computer save on GitHub.'));
		check('the projects are there', $('#nav').textContent.includes('recipe-box') && $('#nav').textContent.includes('garden'));
		check('what only this computer has', text().includes('Only on this computer') && $$('#back-page a.r').length > 0);
	`, func() http.Handler { c = moved(t, github); return c.Page })
	if wrong != "" {
		t.Fatal(wrong)
	}

	code := c.Path("repos", "recipe-box")
	if got := c.Read("repos", "recipe-box", "README.md"); !strings.Contains(got, "Keeps our recipes.") {
		t.Errorf("README = %q", got)
	}
	// It lives in the Forgejo of this computer now, with all that GitHub had, so that the copy
	// can be switched on again without losing a branch or a tag there.
	if got, want := gitSays(t, code, "remote", "get-url", "origin"), "ssh://git@localhost:2222/me/recipe-box.git"; got != want {
		t.Errorf("origin is %s, want %s", got, want)
	}
	refs := func(dir string) string {
		return gitSays(t, dir, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/tags")
	}
	if forge, there := refs(c.Path("forge", "me", "recipe-box.git")), refs(filepath.Join(c.GitHub, "octo", "recipe-box")); forge != there || !strings.Contains(there, "refs/tags/v1") || !strings.Contains(there, "refs/tags/v0") || !strings.Contains(there, "refs/heads/idea") {
		t.Errorf("Forgejo has\n%s\nand GitHub\n%s", forge, there)
	}
	for path, want := range map[string]string{
		"vault/recipe-box/research/oven.md": "# Oven\n\nBakes at 230.\n",
		"vault/recipe-box/memory/MEMORY.md": "- They like bread\n",
		"vault/garden/research/beds.md":     "# Beds\n\nTwo of them.\n",
		"vault/Loose notes/idea.md":         "# Idea\n\nA thought.\n",
	} {
		if got := c.Read(filepath.FromSlash(path)); got != want {
			t.Errorf("%s = %q", path, got)
		}
	}
	if items, _ := filepath.Glob(c.Path("vault", "recipe-box", "backlog", "items", "00*.md")); len(items) < 2 {
		t.Errorf("of its work there is %v", items)
	}
	if _, err := os.Stat(c.Path("vault", "recipe-box", "research", "router.md")); err == nil {
		t.Error("a file with a password was online")
	}
	if got := machine.Request(c.Page, "GET", "http://localhost/api/versions/recipe-box/research/oven.md", "").Body.String(); strings.Count(got, `"id"`) != 2 {
		t.Errorf("the versions of a note: %s", got)
	}

	// Nothing was sent, and nothing is before the user turns it on. Then it goes on where it was.
	notes := filepath.Join(c.GitHub, "octo", "my-notes")
	before, _ := holds(t, notes)
	c.put("vault/recipe-box/research/oven.md", "# Oven\n\nBakes at 240.\n")
	c.asks("now", "{}")
	if after, all := holds(t, notes); after != before || strings.Contains(all, "Bakes at 240.") {
		t.Errorf("GitHub had\n%sand has\n%s", before, after)
	}
	if refused := c.asks("on", `{"place":"github","repository":"my-notes","online":{"recipe-box":true,"garden":true,":notes":true}}`); refused != "" {
		t.Fatal(refused)
	}
	c.asks("now", "{}")
	if at := c.savedNotes().Places[1]; at.Problem != "" {
		t.Errorf("saving there again: %+v", at)
	}
	after, all := holds(t, notes)
	if !strings.Contains(all, "Bakes at 240.") || !strings.Contains(all, "Bakes at 220.") || strings.Count(after, "\n") != strings.Count(before, "\n") {
		t.Errorf("GitHub had\n%sand has\n%s", before, after)
	}
	if said := machine.Request(c.Page, "POST", "http://localhost/api/copies/recipe-box/copy", "{}").Body.String(); said != nothingWrong {
		t.Errorf("switching the copy of its code on: %s", said)
	}
}

// What fails says so, changes nothing that is here, and can be done again.
func TestBringingBackAgainGoesOnWhereItFailed(t *testing.T) {
	github := broken(t)
	c := moved(t, github)
	branch := ""
	for name := range strings.FieldsSeq(gitSays(t, filepath.Join(github, "octo", "my-notes"), "for-each-ref", "--format=%(refname:lstrip=2)")) {
		if strings.HasPrefix(name, "recipe-box-") {
			branch = name
		}
	}
	back := func(here, repository, branch string) string {
		return machine.Request(c.Page, "POST", "http://localhost/api/back", `{"name":"recipe-box","address":"https://github.com/octo/recipe-box.git","home":true,"here":`+here+`,"place":"github","repository":"`+repository+`","branch":"`+branch+`"}`).Body.String()
	}
	offered := func() string {
		return machine.Request(c.Page, "POST", "http://localhost/api/back/look", `{"repository":"my-notes"}`).Body.String()
	}
	const isLeft = `{"name":"recipe-box","server":"GitHub","address":"https://github.com/octo/recipe-box.git","here":false`
	origin := func() string { return gitSays(t, c.Path("repos", "recipe-box"), "remote", "get-url", "origin") }
	if said := back("false", "octo/other", branch); !strings.Contains(said, `"step":"saved","state":"failed","text":"There is no such repository."`) || strings.Contains(said, `"done":true`) {
		t.Fatal(said)
	}
	c.put("vault/recipe-box/research/oven.md", "# Mine\n")
	c.Fail["POST /api/v1/user/repos"] = http.StatusInternalServerError
	if said := back("false", "octo/my-notes", branch); !strings.Contains(said, `"step":"server","state":"failed"`) || !strings.Contains(origin(), "github.com") {
		t.Errorf("without a home in Forgejo: %s, and origin is %s", said, origin())
	}
	if there := offered(); !strings.Contains(there, isLeft) {
		t.Errorf("what is left to do is not offered: %s", there)
	}
	clear(c.Fail)
	if said := back("false", "octo/my-notes", branch); !strings.Contains(said, `"done":true`) || !strings.Contains(said, `"kept":["research/oven.md"]`) || !strings.Contains(origin(), "localhost:2222") {
		t.Errorf("in the end: %s, and origin is %s", said, origin())
	}
	if got := c.Read("vault", "recipe-box", "research", "oven.md"); got != "# Mine\n" {
		t.Errorf("a note of this computer became %q", got)
	}
	if there := offered(); strings.Contains(there, isLeft) {
		t.Errorf("it is offered though it is here: %s", there)
	}
	if said := back("false", "octo/my-notes", branch); !strings.Contains(said, "There is already a project called recipe-box") {
		t.Errorf("once more: %s", said)
	}
	if said := back("true", "octo/my-notes", "main"); !strings.Contains(said, "There are no such notes any more") {
		t.Errorf("a branch that qbs did not make: %s", said)
	}

	// Its code is lost, and its notes are still here.
	if err := os.RemoveAll(c.Path("repos", "recipe-box")); err != nil {
		t.Fatal(err)
	}
	if said := back("false", "octo/my-notes", branch); !strings.Contains(said, `"done":true`) {
		t.Errorf("the code alone: %s", said)
	}
	if got := c.Read("vault", "recipe-box", "research", "oven.md"); got != "# Mine\n" {
		t.Errorf("then a note of this computer became %q", got)
	}
}
