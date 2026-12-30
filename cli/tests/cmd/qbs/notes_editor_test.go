package qbs_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// writer has what the tests of the editor share: outside writes a file as another program
// does, or deletes it, and file reads one.
const writer = `
	const outside = async (path, text) => { await fetch('/outside?path=' + path, { method: text === undefined ? 'DELETE' : 'PUT', body: text }); };
	const file = async path => (await fetch('/outside?path=' + path)).text();
	const text = () => [...$('.cm-content').querySelectorAll('.cm-line')].map(l => l.textContent).join('\n');
	const write = more => {
		$('.cm-content').focus();
		const all = f.contentWindow.getSelection(); all.selectAllChildren($('.cm-content')); all.collapseToEnd();
		f.contentDocument.execCommand('insertText', false, more);
	};
	const key = (at, key, more) => at.dispatchEvent(new f.contentWindow.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more }));
	const save = () => key($('.cm-content'), 's', { ctrlKey: true });
	const said = () => $('#write-said').textContent;
	const visit = async path => { const old = f.contentDocument; f.contentWindow.location.href = path; await until('another page', () => f.contentDocument !== old && f.contentDocument.readyState === 'complete' && $('#nav button')); };
	const editor = () => until('the editor', () => $('.cm-content') && said() !== 'Opening…');
	const A = 'app/.research/shop/a.md', open = '/?project=app&open=app/research/shop/a.md';
`

// notesPage serves the projects in folder, with their files for the tests at /outside.
func notesPage(t *testing.T, files map[string]string) func() http.Handler {
	folder := machine.Projects(t, files)
	return func() http.Handler {
		h := page(t, program, folder)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/outside" {
				h.ServeHTTP(w, r)
				return
			}
			path := filepath.Join(folder, filepath.FromSlash(r.URL.Query().Get("path")))
			switch r.Method {
			case http.MethodPut:
				text, _ := io.ReadAll(r.Body)
				_ = os.WriteFile(path, text, 0o644)
			case http.MethodDelete:
				_ = os.Remove(path)
			default:
				text, err := os.ReadFile(path)
				if err != nil {
					text = []byte("no file")
				}
				_, _ = w.Write(text)
			}
		})
	}
}

var oneNote = map[string]string{"app/.research/shop/a.md": "---\nowner: me\n---\n# Refunds\n\nOne.\n", "app/.backlog/items/001-a.md": "---\ntitle: Item\nstatus: open\n---\n"}

func TestANoteIsMadeChangedRenamedAndDeletedOnThePage(t *testing.T) {
	wrong := browser.Play(t, writer+`
		await visit('/?project=app');
		$('#new-note').click();
		check('the title comes first', f.contentDocument.activeElement.name === 'title');
		type($('#ask [name=title]'), 'How  shipping works?');
		type($('#ask [name=area]'), 'Shop');
		check('it says where the note goes', $('#ask-path').textContent.includes('research/shop/how-shipping-works.md'));
		$('#ask form').requestSubmit();
		await editor();
		check('it starts with its title', text() === '# How shipping works?\n\n');
		write('It **ships**, see [refunds](a.md).');
		await until('how it reads', () => $('#look strong')?.textContent === 'ships' && $('#look a').getAttribute('href').includes('open=app%2Fresearch%2Fshop%2Fa.md'));
		check('it says that it is not saved', said().startsWith('Not saved yet'));
		save();
		await until('Saved', () => said() === 'Saved');
		check('it is in the file', await file('app/.research/shop/how-shipping-works.md') === '# How shipping works?\n\nIt **ships**, see [refunds](a.md).');
		key($('.cm-content'), 'Escape');
		await until('reading', () => $('#rename-note') && !$('.cm-content') && $('#drawer h2').textContent === 'How shipping works?');
		check('the focus is where it was', f.contentDocument.activeElement.id === 'edit-note');

		$('#new-note').click();
		type($('#ask [name=title]'), 'How shipping works'); type($('#ask [name=area]'), 'shop');
		$('#ask form').requestSubmit();
		await until('a refusal', () => $('#ask-refusal').textContent.includes('already a note with that name'));
		$('#ask-cancel').click();

		$('#rename-note').click();
		check('the name is there to change', $('#ask [name=name]').value === 'shop/how-shipping-works');
		type($('#ask [name=name]'), 'post/shipping');
		$('#ask form').requestSubmit();
		await until('the new name', () => $('#drawer .num')?.textContent === 'research/post/shipping.md');
		check('the old file is gone', await file('app/.research/shop/how-shipping-works.md') === 'no file');

		$('#delete-note').click();
		await until('what becomes of it', () => $('#ask-back').textContent.startsWith('You can bring it back later'));
		$('#ask form').requestSubmit();
		await until('the reader to close', () => $('#drawer').hidden);
		check('the file is gone', await file('app/.research/post/shipping.md') === 'no file');
		check('the other note is not', (await file(A)).includes('One.'));
	`, notesPage(t, oneNote))
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestAChangeFromElsewhereIsShownAndNeverOverwritten(t *testing.T) {
	wrong := browser.Play(t, writer+`
		await visit(open);
		await until('the note', () => $('#drawer .md').textContent.includes('One.'));
		await outside(A, '# Refunds\n\nTwo.\n');
		await until('the change while reading', () => $('#drawer .md').textContent.includes('Two.'));

		$('#edit-note').click(); await editor();
		await outside(A, '# Refunds\n\nThree.\n');
		await until('the change while editing', () => text().includes('Three.'));
		check('nothing is unsaved', !said().startsWith('Not saved'));

		write('Mine.');
		await outside(A, '# Refunds\n\nTheirs.\n');
		await until('the warning', () => $('#see-both'));
		check('what is written stays', text().includes('Mine.'));
		save();
		await until('both', () => $('.cm-merge-a') && $('.cm-merge-b'));
		check('both show', $('.cm-merge-a').textContent.includes('Theirs.') && $('.cm-merge-b').textContent.includes('Mine.'));
		check('nothing is overwritten', await file(A) === '# Refunds\n\nTheirs.\n');
		key($('.cm-merge-b .cm-content'), 's', { ctrlKey: true }); await wait(1000);
		check('a key does not choose', await file(A) === '# Refunds\n\nTheirs.\n');
		$('.cm-merge-b .cm-content').focus();
		await outside(A, '# Refunds\n\nNewer.\n');
		await until('the newer file', () => $('.cm-merge-a').textContent.includes('Newer.'));
		check('the focus is where it was', f.contentDocument.activeElement === $('.cm-merge-b .cm-content'));
		await outside(A, '# Refunds\n\nTheirs.\n');
		await until('the file as it was', () => $('.cm-merge-a').textContent.includes('Theirs.'));
		$('.cm-merge-revert button').click();
		await until('their part in mine', () => $('.cm-merge-b').textContent.includes('Theirs.'));

		$('#use-file').click();
		check('theirs', text() === '# Refunds\n\nTheirs.\n');
		write('Again.'); await outside(A, 'Other'); save(); // before the page could notice
		await until('both again', () => $('#keep-mine'));
		check('still nothing is overwritten', await file(A) === 'Other');
		$('#keep-mine').click();
		await until('mine to be saved', () => !$('#write-both') && said() === 'Saved');
		check('mine', await file(A) === '# Refunds\n\nTheirs.\nAgain.');

		write(' More.'); await outside(A);
		await until('that it is gone', () => $('#write-note').textContent.includes('deleted or renamed'));
		save();
		await until('it to be there again', () => said() === 'Saved');
		check('it is written again', (await file(A)).endsWith('Again. More.'));
	`, notesPage(t, oneNote))
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestUnsavedTextOutlivesItsWindow(t *testing.T) {
	wrong := browser.Play(t, writer+`
		await visit(open + '&edit=1'); await editor();
		write('Not saved.');
		await visit('/'); // at once, before a pause in the typing
		const line = await until('it on Home', () => $$('.r').find(r => r.textContent.includes('not saved yet')));
		check('the file is as it was', !(await file(A)).includes('Not saved.'));
		line.click(); await editor();
		check('it is there', text().endsWith('Not saved.'));

		await outside(A, 'Changed while the window was closed');
		await visit('/'); await visit(open);
		check('the reader says so', (await until('the banner', () => $('.unsaved'))).textContent.includes('not saved yet'));
		$('#edit-note').click(); await editor();
		check('and that the file changed', $('#see-both') && text().endsWith('Not saved.'));
		key($('.cm-content'), 'Escape');
		(await until('the banner again', () => $('#drop-draft'))).click();
		$('#ask form').requestSubmit();
		await until('it to go', () => !$('.unsaved') && !$('#ask').open);
		$('#edit-note').click(); await editor();
		check('the file is what is left', text() === 'Changed while the window was closed');
		const slash = new f.contentWindow.KeyboardEvent('keydown', { key: '/', bubbles: true, cancelable: true });
		$('.cm-content').dispatchEvent(slash);
		check('a slash can be typed', !slash.defaultPrevented && f.contentDocument.activeElement === $('.cm-content'));

		// Another window of this browser keeps its text. This one has none, and leaves it.
		const kept = 'qbs.note.app/research/shop/a.md';
		f.contentWindow.localStorage.setItem(kept, JSON.stringify({ text:'Of another window', version:'x' }));
		key($('.cm-content'), 'Escape');
		await until('reading', () => !$('.cm-content') && $('#resume-note'));
		check('the other text stays', f.contentWindow.localStorage.getItem(kept).includes('Of another window'));
		f.contentWindow.localStorage.removeItem(kept);

		// A browser that keeps nothing still has the text while the page is open.
		f.contentWindow.Storage.prototype.setItem = () => { throw new Error('full'); };
		$('#edit-note').click(); await editor();
		write(' Held.');
		key($('.cm-content'), 'Escape');
		(await until('the banner', () => $('#resume-note'))).click(); await editor();
		check('the text is still there', text().endsWith('Held.'));
	`, notesPage(t, oneNote))
	if wrong != "" {
		t.Error(wrong)
	}
}

// Whatever a request names, only notes of the project change.
func TestNoRequestChangesAFileOutsideTheNotes(t *testing.T) {
	folder := machine.Projects(t, map[string]string{
		"private.md": "private", "repos/app/README.md": "private", "repos/app/.git/HEAD": "", "repos/app/.research/a.md": "a", "repos/app/.backlog/items/001-a.md": "item", "repos/other/.research/b.md": "b",
	})
	links := os.Symlink("../../../private.md", filepath.Join(folder, "repos/app/.research/link.md")) == nil && os.Symlink(".", filepath.Join(folder, "repos/app/.specs")) == nil
	if !links && runtime.GOOS != "windows" {
		t.Fatal("no symbolic links here")
	}
	h := page(t, program, filepath.Join(folder, "repos"))
	for _, path := range []string{
		"app/research/..%2f..%2fREADME.md", "app/research/..%5c..%5cREADME.md", "app/research/link.md", "app/specs/README.md", "app/backlog/items/001-a.md",
		"app/README.md", "..%2fother/research/b.md", "none/research/a.md", "app/research/C:%5cx.md",
	} {
		for _, call := range [][2]string{{"GET", ""}, {"PUT", `{"text":"spoiled","version":""}`}, {"DELETE", `{"version":""}`}} {
			if rec := machine.Request(h, call[0], "http://localhost/api/text/"+path, call[1]); rec.Code < 400 {
				t.Errorf("%s %s = %d %s", call[0], path, rec.Code, rec.Body)
			}
		}
		if rec := machine.Request(h, "POST", "http://localhost/api/rename-note/"+path, `{"name":"mine"}`); rec.Code < 400 {
			t.Errorf("rename %s = %d %s", path, rec.Code, rec.Body)
		}
	}
	for _, name := range []string{"../../README", `..\\..\\README`, "/README", "C:/x"} {
		if rec := machine.Request(h, "POST", "http://localhost/api/rename-note/app/research/a.md", `{"name":"`+name+`"}`); rec.Code < 400 {
			t.Errorf("rename to %s = %d %s", name, rec.Code, rec.Body)
		}
	}
	if links {
		// .specs is a link to the project itself, so there is no place for a spec.
		if rec := machine.Request(h, "POST", "http://localhost/api/new-note/app", `{"folder":"specs","title":"new"}`); rec.Code < 400 {
			t.Errorf("new spec = %d %s", rec.Code, rec.Body)
		}
	}
	for path, want := range map[string]string{"private.md": "private", "repos/app/README.md": "private", "repos/app/.research/a.md": "a", "repos/app/.backlog/items/001-a.md": "item", "repos/other/.research/b.md": "b"} {
		if text, _ := os.ReadFile(filepath.Join(folder, filepath.FromSlash(path))); string(text) != want {
			t.Errorf("%s holds %q", path, text)
		}
	}
	form, _ := http.NewRequest("PUT", "http://localhost/api/text/app/research/a.md", strings.NewReader(url.Values{"text": {"x"}}.Encode()))
	form.Header.Set("content-type", "text/plain")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, form)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("another website could change a note: %d", rec.Code)
	}
}
