package qbs_test

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// kitchen is a computer with the notes of three projects and one of no project. That of the
// client is not to leave it, and what looks like a password is made up.
func kitchen(t *testing.T) *computer {
	c := newComputer(t)
	if err := os.Remove(c.Path(".config", "qbs", "saving.json")); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		"repos/recipes/.research/oven.md":       "# Oven\n\nBakes at 220.\n",
		"repos/recipes/.specs/shop/spec.md":     "# Shop\n\nSells bread.\n",
		"repos/recipes/.research/router.md":     "# Router\n\nPassword: hunter2!\n",
		"repos/recipes/.research/film.bin":      "\xff\xfe" + strings.Repeat("x", 2<<20),
		"repos/client-work/.research/secret.md": "# Plan\n\nOnly for the client.\n",
		"repos/garden/.research/beds.md":        "# Beds\n\nTwo of them.\n",
		"vault/client-work/project.md":          "---\nname: \"Client work\"\nsave-online: false\n---\n",
		"vault/Loose notes/idea.md":             "# Idea\n\nA thought.\n",
	} {
		c.put(path, text)
	}
	return c
}

// put writes a file below the home folder.
func (c *computer) put(path, text string) {
	c.T.Helper()
	at := c.Path(filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		c.T.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		c.T.Fatal(err)
	}
}

// asks sends body to what the page asks about saving, and returns why it was refused, or "".
func (c *computer) asks(what, body string) string {
	c.T.Helper()
	var said struct{ Refusal, Error string }
	if err := json.Unmarshal(machine.Request(c.Page, "POST", "http://localhost/api/saving/"+what, body).Body.Bytes(), &said); err != nil {
		c.T.Fatal(err)
	}
	return said.Refusal + said.Error
}

type savedPlace struct {
	Place, Repository, URL, Problem string
	On, Here, Attention, Again      bool
	Saved                           *string
}

type savedNotes struct {
	Places   []savedPlace
	Projects []struct {
		Project, Online string
		LeftOut         []struct {
			Path, ID string
			Away     bool
			Found    []struct {
				What string
				Line int
			}
		}
		Large []struct{ Path string }
		Sent  []struct{ Place, Branch, URL string }
	}
}

func (c *computer) savedNotes() (now savedNotes) {
	c.T.Helper()
	text := machine.Request(c.Page, "GET", "http://localhost/api/saving", "").Body.String()
	if strings.Contains(text, "hunter2") || strings.Contains(text, machine.ForgejoToken) || strings.Contains(text, machine.GitHubToken) {
		c.T.Errorf("the page was sent a password or key: %s", text)
	}
	if err := json.Unmarshal([]byte(text), &now); err != nil {
		c.T.Fatal(err)
	}
	return now
}

// holds returns the files in each branch of the repository at dir, and all that is in it at
// all: names, commits and contents.
func holds(t *testing.T, dir string) (files, all string) {
	t.Helper()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"--git-dir", dir}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return string(out)
	}
	for branch := range strings.Lines(git("for-each-ref", "--format=%(refname:short)")) {
		branch = strings.TrimSpace(branch)
		project := branch[:strings.LastIndex(branch, "-")]
		files += project + ": " + strings.Join(strings.Split(strings.Trim(git("ls-tree", "-r", "-z", "--name-only", branch), "\x00"), "\x00"), ", ") + "\n"
		all += branch + "\n"
	}
	for line := range strings.Lines(git("cat-file", "--batch-all-objects", "--batch-check=%(objectname)")) {
		all += git("cat-file", "-p", strings.TrimSpace(line))
	}
	return files, all
}

// saves is for the scripts of pages: saved ends after the save that runs, if any, and one more.
// A script ends with it, or qbs would be stopped while it still writes to the test's folder.
const saves = `const saved = () => fetch('/api/saving/now', { method:'POST', headers:{ 'content-type':'application/json' }, body:'{}' });
`

const onGitHub = `{"place":"github","repository":"my-notes","online":{"recipes":true,"garden":false,":notes":true}}`

func TestNotesAreSavedInForgejoAndOnlyWhatMayGoOnGitHub(t *testing.T) {
	c := kitchen(t)
	if refused := c.asks("now", "{}"); refused != "" {
		t.Fatal(refused)
	}
	everything := "client-work: research/secret.md\ngarden: research/beds.md\nloose: loose/Loose notes/idea.md\nrecipes: research/oven.md, specs/shop/spec.md\n"
	files, all := holds(t, c.Path("forge", "me", "qbs-notes.git"))
	if files != everything || strings.Contains(all, "hunter2") {
		t.Errorf("Forgejo has:\n%s", files)
	}
	if asked, _ := os.ReadFile(c.Path("github", "asked")); len(asked) > 0 {
		t.Errorf("GitHub was asked before it was turned on: %s", asked)
	}

	if refused := c.asks("on", onGitHub); refused != "" {
		t.Fatal(refused)
	}
	c.asks("now", "{}")
	files, all = holds(t, c.Path("github", "octo", "my-notes"))
	if want := "loose: loose/Loose notes/idea.md\nrecipes: research/oven.md, specs/shop/spec.md\n"; files != want {
		t.Errorf("GitHub has:\n%swant\n%s", files, want)
	}
	asked := c.Read("github", "asked")
	for _, no := range []string{"client", "garden", "Two of them", "hunter2", "router.md", c.Home} {
		if strings.Contains(all, no) || strings.Contains(asked, no) {
			t.Errorf("GitHub knows of %q", no)
		}
	}
	if strings.Count(asked, "repo view octo/my-notes") < 3 { // to make it, and before each push
		t.Errorf("GitHub was not asked before each push:\n%s", asked)
	}
	now := c.savedNotes()
	for i, want := range []string{"me/qbs-notes", "octo/my-notes"} {
		if at := now.Places[i]; !at.On || at.Problem != "" || at.Repository != want || at.Saved == nil {
			t.Errorf("it shows %+v", at)
		}
	}
	for _, p := range now.Projects {
		if p.Project == "recipes" && (len(p.LeftOut) != 1 || p.LeftOut[0].Path != "research/router.md" || p.LeftOut[0].Found[0].Line != 3 || len(p.Large) != 1 || len(p.Sent) != 2) {
			t.Errorf("of recipes it shows %+v", p)
		}
	}

	// Without anything new nobody is asked. A change goes to both, and a new project to Forgejo.
	before := c.Read("github", "asked")
	c.asks("now", "{}")
	if c.Read("github", "asked") != before {
		t.Error("GitHub was asked though nothing had changed")
	}
	c.put("repos/recipes/.research/oven.md", "# Oven\n\nBakes at 230.\n")
	c.put("repos/new-thing/.research/a.md", "# New\n")
	c.asks("now", "{}")
	files, all = holds(t, c.Path("github", "octo", "my-notes"))
	if !strings.Contains(all, "Bakes at 230.") || !strings.Contains(all, "Bakes at 220.") || strings.Contains(files, "new-thing") {
		t.Errorf("GitHub then has:\n%s", files)
	}
	if files, _ := holds(t, c.Path("forge", "me", "qbs-notes.git")); !strings.Contains(files, "new-thing") {
		t.Errorf("Forgejo then has:\n%s", files)
	}
	if card := c.Read("vault", "client-work", "project.md"); !strings.Contains(card, "save-online: false") {
		t.Errorf("the client's card:\n%s", card)
	}
}

func TestNothingGoesWhereOthersMaySeeIt(t *testing.T) {
	c := kitchen(t)
	c.asks("on", onGitHub)
	c.asks("now", "{}")
	forge, github := c.Path("forge", "me", "qbs-notes.git"), c.Path("github", "octo", "my-notes")
	_, had := holds(t, github)
	c.put("github/octo/my-notes/public", "")
	c.Mirrors["qbs-notes"] = "git@github.com:octo/qbs-notes.git"
	_, passed := holds(t, forge)
	c.put("repos/recipes/.research/oven.md", "# Oven\n\nBroken.\n")
	c.asks("now", "{}")
	if _, has := holds(t, github); has != had {
		t.Error("notes went to a repository that everybody can see")
	}
	if _, has := holds(t, forge); has != passed {
		t.Error("notes went to a repository that passes them on")
	}
	now := c.savedNotes()
	if at := now.Places[0]; !at.Attention || !strings.Contains(at.Problem, "sends a copy of what it gets to somewhere else") {
		t.Errorf("of Forgejo it shows %+v", at)
	}
	if at := now.Places[1]; !at.Attention || !strings.Contains(at.Problem, "does not say that the repository octo/my-notes is private") || at.Saved == nil {
		t.Errorf("of GitHub it shows %+v", at)
	}
	// Turning it on again does not help either.
	if refused := c.asks("on", onGitHub); !strings.Contains(refused, "is private") {
		t.Errorf("it was turned on: %q", refused)
	}
	if err := os.Remove(filepath.Join(github, "public")); err != nil {
		t.Fatal(err)
	}
	delete(c.Mirrors, "qbs-notes")
	c.asks("now", "{}")
	for i, dir := range []string{forge, github} {
		if _, has := holds(t, dir); !strings.Contains(has, "Broken.") || c.savedNotes().Places[i].Problem != "" {
			t.Errorf("once it is private again: %+v", c.savedNotes().Places[i])
		}
	}
}

func TestWhatSomebodyDidToTheSavedNotesStays(t *testing.T) {
	c := kitchen(t)
	c.asks("on", onGitHub)
	c.asks("now", "{}")
	github := c.Path("github", "octo", "my-notes")
	branch := func(project string) string {
		for _, p := range c.savedNotes().Projects {
			if p.Project == project {
				for _, s := range p.Sent {
					if s.Place == "github" {
						return s.Branch
					}
				}
			}
		}
		t.Fatalf("no branch for %s", project)
		return ""
	}
	// Somebody deletes a note there.
	was := branch("recipes")
	work := c.Path("by-hand")
	for _, args := range [][]string{{"clone", "-q", "-b", was, github, work}, {"-C", work, "rm", "-q", "research/oven.md"}, {"-C", work, "commit", "-q", "-m", "by hand"}, {"-C", work, "push", "-q"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	theirs := gitSays(t, github, "rev-parse", was)
	c.put("repos/recipes/.research/oven.md", "# Oven\n\nNew.\n")
	c.asks("now", "{}")
	at := c.savedNotes().Places[1]
	if gitSays(t, github, "rev-parse", was) != theirs || !at.Attention || !at.Again || !strings.Contains(at.Problem, "Something else changed the branch "+was) {
		t.Errorf("it shows %+v", at)
	}
	if text := c.Read("repos", "recipes", ".research", "oven.md"); text != "# Oven\n\nNew.\n" {
		t.Errorf("the note here is now %q", text)
	}
	if refused := c.asks("again", `{"place":"github"}`); refused != "" {
		t.Fatal(refused)
	}
	c.asks("now", "{}")
	if now := branch("recipes"); now != was+"--2" || gitSays(t, github, "rev-parse", was) != theirs || !strings.Contains(gitSays(t, github, "show", now+":research/oven.md"), "New.") {
		t.Errorf("it goes on in %s", now)
	}

	// Somebody deletes a branch, and then the whole repository.
	loose := branch(":notes")
	gitSays(t, github, "branch", "-D", loose)
	c.put("vault/Loose notes/idea.md", "# Idea\n\nBetter.\n")
	c.asks("now", "{}")
	if at := c.savedNotes().Places[1]; !at.Again || !strings.Contains(at.Problem, "was deleted") || strings.Contains(gitSays(t, github, "branch"), loose) {
		t.Errorf("without the branch: %+v", at)
	}
	if err := os.RemoveAll(github); err != nil {
		t.Fatal(err)
	}
	c.put("vault/Loose notes/idea.md", "# Idea\n\nBest.\n")
	c.asks("now", "{}")
	if at := c.savedNotes().Places[1]; !at.Again || !strings.Contains(at.Problem, "has no repository octo/my-notes any more") {
		t.Errorf("without the repository: %+v", at)
	}
	// Also at the next looks, when qbs asks about what it sent without hearing back.
	c.asks("now", "{}")
	if at := c.savedNotes().Places[1]; !at.Again || !strings.Contains(at.Problem, "has no repository octo/my-notes any more") {
		t.Errorf("without the repository, later: %+v", at)
	}
	if _, err := os.Stat(github); err == nil {
		t.Error("it was made again without a word of the user's")
	}
	c.asks("again", `{"place":"github"}`)
	c.asks("now", "{}")
	if files, _ := holds(t, github); !strings.Contains(files, "idea.md") || !strings.Contains(files, "oven.md") {
		t.Errorf("made again, it has:\n%s", files)
	}
}

func TestSavingGoesOnOnceTheServerAnswersAgain(t *testing.T) {
	c := kitchen(t)
	c.asks("on", onGitHub)
	c.asks("now", "{}")
	c.put("github/offline", "")
	c.put("repos/recipes/.research/oven.md", "# Oven\n\nOffline.\n")
	c.asks("now", "{}")
	if at := c.savedNotes().Places[1]; at.Attention || !strings.Contains(at.Problem, "GitHub does not answer") {
		t.Errorf("offline: %+v", at)
	}
	if err := os.Remove(c.Path("github", "offline")); err != nil {
		t.Fatal(err)
	}
	c.Offline = true // gh answers and Git does not
	c.asks("now", "{}")
	if at := c.savedNotes().Places[1]; !strings.Contains(at.Problem, "GitHub does not answer") {
		t.Errorf("offline for Git: %+v", at)
	}
	c.Offline = false
	c.asks("now", "{}")
	if _, all := holds(t, c.Path("github", "octo", "my-notes")); !strings.Contains(all, "Offline.") || c.savedNotes().Places[1].Problem != "" {
		t.Errorf("back again: %+v", c.savedNotes().Places[1])
	}
}

func TestSavingOnThePage(t *testing.T) {
	wrong := browser.Play(t, saves+`
		const text = s => $(s)?.textContent ?? '', button = (label, of = 'button, a.btn') => $$(of).find(b => b.textContent.trim() === label);
		(await until('Home', () => $('.projects') && $('[data-to=setup]'))).click();
		const row = name => $$('.con').find(r => r.querySelector('b')?.textContent === name);
		await until('Forgejo is on', () => row('Your notes in Forgejo')?.querySelector('[aria-label=Ready]'));
		await until('GitHub is not', () => row('Online backup')?.textContent.includes('Your notes are on this computer only.'));
		$('#change-save-github').click();
		const box = name => $('[name="of ' + name + '"]');
		await until('the form', () => box('recipes'));
		check('the usual ones are ticked', box('recipes').checked && box('garden').checked && box(':notes').checked);
		check('the one that stays here is not', !box('client-work').checked);
		box('garden').click();
		type($('#edit-repository'), 'a name');
		$('#edit .btn.primary').click();
		await until('the refusal', () => text('#edit').includes('This name does not work.'));
		check('what was ticked stays', !box('garden').checked && box('recipes').checked);
		type($('#edit-repository'), 'my-notes');
		$('#edit .btn.primary').click();
		await until('it is on', () => $('#change-stop-github'));
		// The first save takes a while, and this answers after it.
		await saved();
		await until('it is saved', () => row('Your notes on GitHub')?.textContent.includes('In octo/my-notes, which is private. Last saved just now.'));
		check('what qbs can do says so', text('.do').includes('Save your notes on GitHub'));

		$$('#setup a').find(a => a.textContent.startsWith('What is saved')).click();
		await until('the page', () => $('#lists h1')?.textContent === 'Saved notes' && button('No key in it'));
		check('it names the file and why', text('#lists').includes('research/router.md') && text('#lists').includes('A password, line 3'));
		check('it does not say the password', !text('#lists').includes('hunter2'));
		check('it names the large file', text('#lists').includes('research/film.bin') && text('#lists').includes('2.0 MB'));
		const online = name => $('.sw[data-of="' + name + '"]');
		check('the switches', online('recipes').checked && !online('garden').checked && !online('client-work').checked);
		online('garden').click();
		await until('it is chosen', () => online('garden').checked && !online('garden').closest('.tg').textContent.includes('Stays on'));
		await saved();
		await until('it is saved too', () => online('garden').checked && online('garden').closest('.tg').textContent.includes('GitHub'));
		button('No key in it').click();
		await until('the question', () => $('#ask').open);
		$('#ask .primary').click();
		await until('it is settled', () => !text('#lists').includes('A password, line 3'));

		$('#nav button').click();
		await until('Home', () => $('.projects'));
		await until('the time', () => text('#home-head').includes('Notes saved just now'));
		check('nothing about saving waits', !text('#lists').includes('not saved') && !text('#lists').includes('only on this computer online'));
		$('#new').click();
		await until('New project', () => $('[name=saveOnline]') && !$('[name=saveOnline]').closest('label').hidden);
		await saved();`,
		func() http.Handler { return kitchen(t).Page })
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestHomeSaysWhenSavingFailsAndAsksAboutNewProjects(t *testing.T) {
	wrong := browser.Play(t, saves+`
		const line = title => $$('#lists .r').find(r => r.querySelector('.t')?.textContent === title);
		const failed = await until('the failure', () => line('Your notes are not saved on GitHub'));
		check('it says why and since when', failed.textContent.includes('is private') && failed.textContent.includes('Last saved'));
		check('the top says so', $('#home-head').textContent.includes('Saving needs attention'));
		check('it names what may hold a key', !!line('A file is only on this computer'));
		const asks = await until('the new project', () => line('Save the notes of new-thing online?'));
		check('nothing asks about the client', !line('Save the notes of client-work online?'));
		asks.querySelector('[data-online=no]').click();
		await until('it is settled', () => !line('Save the notes of new-thing online?'));
		failed.querySelector('.btn').click();
		await until('the page', () => $('#lists h1')?.textContent === 'Saved notes' && $$('#lists .btn').some(b => b.textContent === 'Try again'));
		await saved();`,
		func() http.Handler {
			c := kitchen(t)
			c.asks("on", onGitHub)
			c.asks("now", "{}")
			c.put("github/octo/my-notes/public", "")
			c.put("repos/recipes/.research/oven.md", "# Oven\n\nNew.\n")
			c.put("repos/new-thing/.research/a.md", "# New\n")
			c.asks("now", "{}")
			return c.Page
		})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

// The user's yes for such a file counts for the whole folder, so the page has to know it also
// when something else was found in the file.
func TestThePageKnowsThatAFileWithAKeyIsBehindALink(t *testing.T) {
	c := kitchen(t)
	c.put("elsewhere/plan.md", "Password: hunter2!\n")
	machine.Link(t, c.Path("elsewhere"), c.Path("repos", "recipes", ".artifacts"))
	c.asks("now", "{}")
	for _, p := range c.savedNotes().Projects {
		for _, l := range p.LeftOut {
			if strings.HasSuffix(l.Path, "plan.md") && l.Away && len(l.Found) == 2 {
				return
			}
		}
	}
	t.Errorf("it shows %+v", c.savedNotes().Projects)
}

// Other tests ask for a save, so that they need not wait. This one does not.
func TestNotesAreSavedByThemselvesOnceSavingIsTurnedOn(t *testing.T) {
	c := kitchen(t)
	if refused := c.asks("on", onGitHub); refused != "" {
		t.Fatal(refused)
	}
	for deadline := time.Now().Add(2 * time.Minute); ; time.Sleep(200 * time.Millisecond) {
		if at := c.savedNotes().Places[1]; at.Saved != nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("nothing was saved: %+v", at)
		}
	}
	if files, _ := holds(t, c.Path("github", "octo", "my-notes")); !strings.Contains(files, "oven.md") {
		t.Errorf("GitHub has:\n%s", files)
	}
}
