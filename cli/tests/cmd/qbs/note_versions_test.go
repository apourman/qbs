package qbs_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

const lister = writer + `
	const versions = () => $$('[data-version]').map(b => b.querySelector('small').textContent);
	const listed = n => until(n + ' versions', () => versions().length === n && !$('#part .blank') && $('#part').textContent);
`

func TestAnEarlierVersionOfANoteComesBackAndGoesAgain(t *testing.T) {
	wrong := browser.Play(t, lister+`
		await visit(open);
		(await until('the button', () => $('#show-versions'))).click();
		await listed(1);
		await outside(A, '# Refunds\n\nSpoiled.\n');
		await listed(2);
		check('the last change shows', $('.diff ins').textContent === 'Spoiled.' && [...$$('.diff del')].some(d => d.textContent.includes('One.')));
		$('[data-version="1"]').click();
		await until('the first', () => $('.diff ins')?.textContent.includes('owner: me'));
		$('[data-way="whole"]').click();
		await until('the text', () => $('#part .md')?.textContent.includes('One.'));
		$('#bring-back').click();
		await until('the way back', () => $('#undo-version'));
		check('it is in the file', await file(A) === '---\nowner: me\n---\n# Refunds\n\nOne.\n');
		check('the spoiled one is still there', versions().length === 3);
		$('#undo-version').click();
		await listed(4);
		check('it is taken back', await file(A) === '# Refunds\n\nSpoiled.\n');
		key(f.contentDocument.body, 'Escape');
		await until('reading', () => $('#edit-note') && $('#drawer .md').textContent.includes('Spoiled.'));
	`, notesPage(t, oneNote))
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestDeletedNotesAreFoundAndComeBack(t *testing.T) {
	wrong := browser.Play(t, lister+`
		await visit(open);
		await until('the note', () => $('#delete-note'));
		await visit('/?project=app&page=notes&notes=deleted');
		await until('nothing yet', () => $('#bin .none'));
		await outside(A); await outside('app/.backlog/items/001-a.md');
		f.contentWindow.dispatchEvent(new Event('focus'));
		await until('both', () => $$('[data-back]').length === 2);
		check('they went at once', $('[data-back-all]').textContent === 'Bring all 2 back');
		$('[data-back="research/shop/a.md"]').click();
		await until('it is back', () => $$('[data-back]').length === 1 && $('#undo-back'));
		check('the file is there', (await file(A)).includes('One.'));
		$('#undo-back').click();
		await until('it is gone again', () => $$('[data-back]').length === 2);
		check('the file is not', await file(A) === 'no file');
		$('#bin a').click();
		await until('what it was', () => $('#part .md') && versions()[0] === 'Deleted');
	`, notesPage(t, oneNote))
	if wrong != "" {
		t.Error(wrong)
	}
}

func TestAProjectWhoseNotesAreAllGoneIsNotForgotten(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"app/.research/a.md": "# A\n\nOne.\n"})
	h := page(t, program, folder)
	if said := got(t, h, "/api/versions/app/research/a.md"); !strings.Contains(said, `"path":"research/a.md"`) {
		t.Fatal(said)
	}
	if err := os.RemoveAll(filepath.Join(folder, "app", ".research")); err != nil {
		t.Fatal(err)
	}
	if said := got(t, h, "/api/overview"); !strings.Contains(said, `"lost":["app"]`) {
		t.Error(said)
	}
	if said := got(t, h, "/api/deleted-notes/app"); !strings.Contains(said, `"path":"research/a.md"`) {
		t.Error(said)
	}
	for _, path := range []string{"/api/deleted-notes/none", "/api/versions/%2e%2e/research/a.md"} {
		if said := got(t, h, path); !strings.Contains(said, "not found") {
			t.Errorf("%s: %s", path, said)
		}
	}
}

// got is what h answers to a request for path.
func got(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil))
	return w.Body.String()
}

// Nobody has the page open, and the change is made by another program.
func TestQbsKeepsVersionsWhileItRuns(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	folder := machine.Projects(t, map[string]string{"app/.research/a.md": "# A\n\nOne.\n"})
	got(t, page(t, program, folder), "/api/app")
	for range 300 {
		time.Sleep(100 * time.Millisecond)
		if found, _ := filepath.Glob(filepath.Join(home, ".local", "share", "qbs", "versions", "app-*.git")); len(found) == 1 {
			if out, _ := exec.Command("git", "--git-dir", found[0], "show", "main:research/a.md").Output(); string(out) == "# A\n\nOne.\n" {
				return
			}
		}
	}
	t.Error("there is no version of the note")
}
