package qbs_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// looseNotes serves a project whose notes are beside its code, for a user whose notes
// folder has notes of no project already. It serves their files at /outside, by their
// paths below the folder that holds both.
func looseNotes(t *testing.T) func() http.Handler {
	return func() http.Handler {
		home := machine.Projects(t, map[string]string{
			"repos/app/.research/a.md":          "# Refunds\n",
			"repos/app/.backlog/items/001-a.md": "---\ntitle: Item\nstatus: open\n---\n",
			"vault/before.md":                   "# From before\n\nAsk the carrier, see [the shape](Ideas/shape.png).\n",
			"vault/Ideas/later.md":              "Deliver by bicycle.\n",
			"vault/Ideas/shape.png":             "not really a picture",
			"vault/Saving status.md":            "**No problems.**\n",
			"vault/Ideas/clip.html":             "<title>Clipping</title>",
		})
		t.Setenv("HOME", home)
		h := page(t, program, filepath.Join(home, "repos"))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/outside" {
				h.ServeHTTP(w, r)
				return
			}
			text, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(r.URL.Query().Get("path"))))
			if err != nil {
				text = []byte("no file")
			}
			_, _ = io.WriteString(w, string(text))
		})
	}
}

func TestNotesOfNoProjectAreOnHomeAndCanBeHandedToOne(t *testing.T) {
	wrong := browser.Play(t, writer+`
		const mine = () => $$('#lists section').find(s => s.querySelector('h2')?.textContent.startsWith('Your notes'));
		const row = title => $$('.r').find(r => r.querySelector('.t').textContent === title);
		await visit('/');
		await until('the notes that were there', () => mine() && row('From before') && row('later'));
		check('the report of the save is no note', !row('Saving status'));
		type($('#q'), 'bicycle');
		await until('search to find one', () => $('#results mark')?.textContent === 'bicycle' && $('#results').textContent.includes('Your notes'));
		await visit('/');

		(await until('the button', () => $('#new-loose'))).click();
		check('the title is all it asks', $$('#ask input').length === 1 && f.contentDocument.activeElement.name === 'title');
		type($('#ask [name=title]'), 'Cheaper shipping');
		check('it says where the note goes', $('#ask-path').textContent.includes('Loose notes/cheaper-shipping.md'));
		$('#ask form').requestSubmit();
		await editor();
		write('Two boxes in one.');
		save();
		await until('Saved', () => said() === 'Saved');
		check('it is a plain file', await file('vault/Loose notes/cheaper-shipping.md') === '# Cheaper shipping\n\nTwo boxes in one.');
		key($('.cm-content'), 'Escape');
		await until('reading', () => $('#move-note'));
		$('#delete-note').click();
		await until('the question to say so', () => $('#ask').textContent.includes('You can bring it back later, under Deleted in your notes'));
		$('#ask-cancel').click();

		$('#rename-note').click();
		check('the whole name is there', $('#ask [name=name]').value === 'Loose notes/cheaper-shipping');
		type($('#ask [name=name]'), 'app/research/mine');
		$('#ask form').requestSubmit();
		await until('a refusal', () => $('#ask-refusal').textContent.includes("a project's"));
		$('#ask-cancel').click();

		$('#move-note').click();
		$('#ask form').requestSubmit();
		await until('the note in the project', () => $('#drawer .num')?.textContent === 'research/cheaper-shipping.md');
		check('it is there', (await file('repos/app/.research/cheaper-shipping.md')).endsWith('Two boxes in one.'));
		(await until('its versions', () => $('#show-versions'))).click();
		await until('the version it came with', () => $('.when') && $('#part').textContent.includes('Two boxes in one.'));
		$('#stop-versions').click();
		check('and gone here', await file('vault/Loose notes/cheaper-shipping.md') === 'no file');

		await visit('/?open=:notes/before.md');
		const picture = (await until('the note', () => $('#drawer .md a'))).getAttribute('href');
		check('what it links to is served', await (await f.contentWindow.fetch(picture)).text() === 'not really a picture');
		$('#item-of-note').click();
		$('#ask form').requestSubmit();
		await until('the item', () => $('#drawer .num')?.textContent === '002' && $('#drawer h2').textContent === 'From before');
		check('with its text', $('#drawer .md').textContent.includes('Ask the carrier'));
		check('the note is gone', await file('vault/before.md') === 'no file');
		check('the others stay', await file('vault/Ideas/later.md') === 'Deliver by bicycle.\n');

		// The item has no frontmatter and the note may be wanted after all.
		await visit('/');
		(await until('the way to what is deleted', () => $$('#lists h2 a.more').find(a => a.textContent === 'Deleted'))).click();
		await until('both notes that went', () => $('[data-back="before.md"]') && $('[data-back="Loose notes/cheaper-shipping.md"]'));
		$('[data-back="before.md"]').click();
		await until('one to be back', () => $('#undo-back') && !$('[data-back="before.md"]'));
		check('it is what it was', (await file('vault/before.md')).startsWith('# From before\n\nAsk the carrier'));
	`, looseNotes(t))
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestAnEarlierVersionOfANoteOfYourOwnComesBack(t *testing.T) {
	wrong := browser.Play(t, lister+`
		await visit('/?open=:notes/Ideas/later.md');
		(await until('the button', () => $('#show-versions'))).click();
		await listed(1);
		check('it says whose note it is', $('#drawer .dhead').textContent.includes('Your notes'));
		$('#stop-versions').click();
		(await until('reading', () => $('#edit-note'))).click(); await editor();
		write('Or on foot.'); save();
		await until('Saved', () => said() === 'Saved');
		await visit('/?open=:notes/Ideas/later.md&versions=1');
		await listed(2);
		check('the last change shows', $('.diff ins').textContent.includes('Or on foot.'));
		check('under the name that people see', !$('.when').textContent.includes('when it was'));
		$('[data-version="1"]').click();
		(await until('the way back', () => $('#bring-back'))).click();
		await until('the way forth', () => $('#undo-version'));
		check('it is in the file', await file('vault/Ideas/later.md') === 'Deliver by bicycle.\n');
		$('#undo-version').click();
		await listed(4);
		check('it is taken back', (await file('vault/Ideas/later.md')).includes('Or on foot.'));

		// A page opens by itself, so its versions are beside its row.
		await visit('/?project=:notes&page=notes');
		(await until('the page', () => $('.pair a[aria-label="Versions of Clipping"]'))).click();
		await until('its version', () => versions().length === 1);
	`, looseNotes(t))
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestAWindowSaysThatAnotherHasUnsavedTextAndLeavesIt(t *testing.T) {
	wrong := browser.Play(t, writer+`
		const kept = 'qbs.note.:notes/before.md';
		await visit('/?open=:notes/before.md&edit=1'); await editor();
		// Stored from this page, as another window stores it, so the note's window hears of it.
		localStorage.setItem(kept, JSON.stringify({ text:'Of another window', version:'x' }));
		check('nothing to say yet', !$('#write-note').textContent.includes('Another window'));
		write('Mine.');
		await until('the warning', () => $('#write-note').textContent.includes('Another window has unsaved text'));
		check('and that it is not kept', said().includes('not kept'));
		check('the other text stays', localStorage.getItem(kept).includes('Of another window'));
		key($('.cm-content'), 'Escape');
		(await until('the banner', () => $('#resume-note'))).click(); await editor();
		check('mine is there while the window is', text().endsWith('Mine.'));

		localStorage.removeItem(kept);
		await until('mine to be kept', () => localStorage.getItem(kept)?.includes('Mine.') && !$('#write-note').textContent.includes('Another window'));
		localStorage.setItem(kept, JSON.stringify({ text:'Of another window', version:'x' }));
		await until('the warning again', () => $('#write-note').textContent.includes('Another window'));
		save();
		await until('Saved', () => said() === 'Saved');
		check('saving leaves the other text', localStorage.getItem(kept).includes('Of another window'));
		localStorage.removeItem(kept);

		// A window that opens the note while another one is writing in it, which holds the lock.
		await visit('/');
		const { version } = await (await fetch('/api/text/:notes/before.md')).json();
		localStorage.setItem(kept, JSON.stringify({ text:'Not saved there', version }));
		let leave;
		navigator.locks.request(kept, { mode:'shared' }, () => new Promise(done => { leave = done; }));
		await until('that window', () => leave);
		await visit('/?open=:notes/before.md&edit=1'); await editor();
		await until('the warning at once', () => $('#write-note').textContent.includes('Another window has unsaved text'));
		check('it starts from that text', text() === 'Not saved there');
		write(' And mine.');
		await until('not kept', () => said().includes('not kept'));
		check('the text of the other stays', JSON.parse(localStorage.getItem(kept)).text === 'Not saved there');
		leave();
		localStorage.removeItem(kept);
	`, looseNotes(t))
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestAPageOfNoProjectShowsItsPicturesAndNothingOfAProject(t *testing.T) {
	home := machine.Projects(t, map[string]string{
		"repos/app/.research/a.md": "# Refunds\n",
		"vault/Clips/page.html":    "<title>Clip</title><img src=shape.png>",
		"vault/Clips/shape.png":    "a picture",
		"vault/app/research/b.md":  "of a project",
	})
	t.Setenv("HOME", home)
	app := startServing(t, program, filepath.Join(home, "repos"))
	mine, stranger := app.Browser(), app.Browser()
	app.Get(mine, app.Opened)

	_, body, at := app.Get(mine, "/files/:notes/Clips/page.html")
	base, found := strings.CutSuffix(at, "Clips/page.html")
	if !strings.Contains(body, "Clip") || !found || !strings.Contains(base, "/open/") {
		t.Fatalf("the page: %s at %s", body, at)
	}
	if status, body, _ := app.Get(stranger, base+"Clips/shape.png"); status != http.StatusOK || body != "a picture" {
		t.Errorf("its picture without the pass = %d %s", status, body)
	}
	for _, path := range []string{"app/research/b.md", "..%2Frepos/app/.research/a.md"} {
		if status, body, _ := app.Get(mine, base+path); status != http.StatusNotFound {
			t.Errorf("%s = %d %s", path, status, body)
		}
	}
}
