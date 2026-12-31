package qbs_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

type savedFolder struct {
	Folder, Problem string
	Current, Old    bool
}

// saved returns the reports the page is sent.
func (c *computer) saved() []savedFolder {
	c.T.Helper()
	var all struct{ Saved []savedFolder }
	body := machine.Request(c.Page, "GET", "http://localhost/api/overview", "").Body.Bytes()
	if err := json.Unmarshal(body, &all); err != nil {
		c.T.Fatalf("%v: %s", err, body)
	}
	return all.Saved
}

// reported gives the folder under the home its report, of age days.
func (c *computer) reported(days int, content string, parts ...string) {
	c.T.Helper()
	dir := c.Path(parts...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		c.T.Fatal(err)
	}
	path := filepath.Join(dir, "Saving status.md")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		c.T.Fatal(err)
	}
	at := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	if err := os.Chtimes(path, at, at); err != nil {
		c.T.Fatal(err)
	}
}

func TestOlderNotesBackupsAreStillSeenAfterAChangeOfFolder(t *testing.T) {
	c := newComputer(t)
	if got := c.saved(); len(got) != 0 {
		t.Errorf("without a report: %+v", got)
	}
	c.reported(0, "**Needs attention.** The disk is full.\n", "vault")
	if got := c.change("notes", `{"folder":"~/notes"}`); got != nothingWrong {
		t.Fatal(got)
	}
	want := []savedFolder{{Folder: "~/vault", Problem: "The disk is full."}}
	if got := c.saved(); len(got) != 1 || got[0] != want[0] {
		t.Errorf("after the change: %+v, want %+v", got, want)
	}
	// A working backup of the new folder does not hide the stopped one of the old.
	c.reported(8, "**No problems.**\n", "vault")
	c.reported(0, "**No problems.**\n", "notes")
	want = []savedFolder{{Folder: "~/notes", Current: true}, {Folder: "~/vault", Old: true}}
	if got := c.saved(); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %+v, want %+v", got, want)
	}

	// A folder of the user's own, left behind, is remembered too.
	c.reported(9, "**No problems.**\n", "notes")
	c.change("notes", `{"folder":"~/third"}`)
	if got := c.saved(); len(got) != 2 || got[1] != (savedFolder{Folder: "~/notes", Old: true}) {
		t.Errorf("the folder left last: %+v", got)
	}
	if settings := c.Read(".config", "qbs", "settings.json"); !strings.Contains(settings, `"earlierNotes": [`) {
		t.Errorf("settings = %s", settings)
	}

	// A cloned repository can carry a link. It never adds a folder to read.
	c.reported(0, "**Needs attention.** Someone else's.\n", "elsewhere")
	if err := os.MkdirAll(c.Path("repos", "cloned"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".backlog", ".specs"} {
		if err := os.Symlink(c.Path("elsewhere"), c.Path("repos", "cloned", name)); err != nil {
			t.Skip("no symbolic links here: ", err)
		}
	}
	if got := c.saved(); len(got) != 2 {
		t.Errorf("a project's link added a report: %+v", got)
	}
}

func TestAnOldFolderDoesNotSayTheNotesOfTheNewOneAreSaved(t *testing.T) {
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('.do'));
		$('#nav button').click();
		await until('Home', () => $('.projects'));
		check('nothing says the notes are saved', !$('#home-head').textContent.includes('saved') && !$('#lists').textContent.includes('Waiting for you'));`, func() http.Handler {
		c := newComputer(t)
		c.reported(0, "**No problems.**\n", "vault")
		c.change("notes", `{"folder":"~/notes"}`)
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestSetupNamesNoFolderWhenItsSettingsCannotBeRead(t *testing.T) {
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('.do'));
		await until('the report', () => $$('.con').some(r => r.textContent.includes('~/vault')));
		check('nothing about an unnamed folder', !$('#setup').textContent.includes('on this computer only.'));`, func() http.Handler {
		c := newComputer(t)
		c.reported(0, "**No problems.**\n", "vault")
		c.write("{", ".config", "qbs", "settings.json")
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestNewProjectMarksNotesThatNoBackupWasOfferedFor(t *testing.T) {
	c := newComputer(t)
	c.Create(`{"name":"unasked","about":"A thing.","code":"here","saveOnline":false,"saveOnlineNotOffered":true}`)
	want := "save-online: false\nsave-online-asked: false\n---\n\nqbs made this card. All of the project's notes are here: while `notes` is `here`, qbs looks for none beside its code.\n\nNo backup was set up when qbs made this project, so its notes stay on this computer. To let a backup save them, change `save-online` to true.\n"
	if card := c.Read("vault", "unasked", "project.md"); !strings.HasSuffix(card, want) {
		t.Errorf("the card:\n%s", card)
	}
	c.Create(`{"name":"refused","about":"A thing.","code":"here","saveOnline":false}`)
	if card := c.Read("vault", "refused", "project.md"); !strings.Contains(card, "save-online: false\n") || strings.Contains(card, "save-online-asked") {
		t.Errorf("a switch turned off is a choice:\n%s", card)
	}
}

func TestSavingScreensSayInWordsWhatFailsAndWhere(t *testing.T) {
	var c *computer
	wrong := browser.Play(t, `
		`+onSetup+`await until('Setup', () => $('.do'));
		$('#nav button').click();
		const waiting = await until('the warnings', () => $('#lists').textContent.includes('Waiting for you') && $('#lists'));
		check('it names the failing folder', waiting.textContent.includes('Saving the notes in ~/vault needs attention') && waiting.textContent.includes('The disk is full.'));
		check('it names the stopped one', waiting.textContent.includes('No backup report for the notes in ~/qbs-notes since '));
		check('the top says so', $('#home-head').textContent.includes('Saving needs attention'));

		$('[data-to=setup]').click();
		const rows = () => $$('.con').filter(r => r.textContent.includes('Online backup'));
		await until('a row for each folder', () => rows().length === 3 && $('.do'));
		const row = folder => rows().find(r => r.textContent.includes(folder));
		check('the old folder fails in words', row('~/vault').textContent.includes('needs attention: The disk is full.'));
		check('the stopped one says how to end it', row('~/qbs-notes').textContent.includes('Delete Saving status.md there if you no longer back these notes up.'));
		check('the working one is fine', row('~/notes').textContent.includes('Saved just now') && row('~/notes').querySelector('[aria-label=Ready]'));
		check('it says they are saved', $('.do').textContent.includes('Save your notes online') && !$('#setup').textContent.includes('on this computer only'));
		$('#new').click();
		await until('the form', () => !$('#create').disabled);
		check('the switch is there', !$('[name=saveOnline]').closest('label').hidden);

		$('[data-to=setup]').click();
		(await until('the folder', () => $('#change-notes'))).click();
		type($('#edit [name=folder]'), '~/third');
		$('#edit .btn.primary').click();
		await until('no backup for it', () => $('#setup').textContent.includes('The notes in ~/third are on this computer only.'));
		check('the others stay', rows().length === 4 && !$('.do').textContent.includes('Save your notes online'));
		$('#new').click();
		await until('the form again', () => !$('#create').disabled);
		check('the switch depends on the current folder', $('[name=saveOnline]').closest('label').hidden);
		type($('[name=name]'), 'Recipe box');
		type($('[name=about]'), 'Keeps our recipes.');
		$('#create').click();
		await until('the project', () => $('.made'));`, func() http.Handler {
		c = newComputer(t)
		c.reported(0, "**Needs attention.** The disk is full.\n", "vault")
		c.reported(9, "**No problems.**\n", "qbs-notes")
		c.reported(0, "**No problems.**\n", "notes")
		if got := c.change("notes", `{"folder":"~/notes"}`); got != nothingWrong {
			t.Fatal(got)
		}
		return c.Page
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	if card := c.Read("third", "recipe-box", "project.md"); !strings.Contains(card, "save-online: false\nsave-online-asked: false\n") {
		t.Errorf("the card:\n%s", card)
	}
}
