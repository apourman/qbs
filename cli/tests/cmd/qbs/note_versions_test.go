package qbs_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
	machine.Home(t, home)
	folder := machine.Projects(t, map[string]string{"app/.research/a.md": "# A\n\nOne.\n"})
	got(t, page(t, program, folder), "/api/app")
	if !machine.Until(func() bool {
		found, _ := filepath.Glob(filepath.Join(home, ".local", "share", "qbs", "versions", "app-*.git"))
		if len(found) != 1 {
			return false
		}
		out, _ := exec.Command("git", "--git-dir", found[0], "show", "main:research/a.md").Output()
		return string(out) == "# A\n\nOne.\n"
	}) {
		t.Error("there is no version of the note")
	}
}

// sent is what h answers to a change that the page asks for.
func sent(t *testing.T, h http.Handler, path string, body any) (int, string) {
	t.Helper()
	text, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w, r := httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "http://localhost"+path, bytes.NewReader(text))
	r.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// deletedIn is the ID of the deleted note at path that the page shows for project.
func deletedIn(t *testing.T, h http.Handler, project, path string) string {
	t.Helper()
	var said struct{ Deleted []struct{ ID, Path string } }
	text := got(t, h, "/api/deleted-notes/"+project)
	if err := json.Unmarshal([]byte(text), &said); err != nil {
		t.Fatal(err, text)
	}
	for _, note := range said.Deleted {
		if note.Path == path {
			return note.ID
		}
	}
	t.Fatalf("%s is not among the deleted notes of %s: %s", path, project, text)
	return ""
}

func TestAnEmptiedProjectStaysInTheMenuAndTellsOfItsNotes(t *testing.T) {
	wrong := browser.Play(t, `
		(await until('the line about its notes', () => $('[data-lost=apart]'))).click();
		await until('its deleted notes', () => $('h1').textContent === 'apart' && $('#bin')?.textContent.includes('specs/one/spec.md'));
		check('it is in the menu', !!$('#nav [data-value=apart]'));
		$('#leave-lost').click();
		await until('the workshop without the line', () => $('.projects') && !$('[data-lost=apart]'));
		check('it is still in the menu', !!$('#nav [data-value=apart]'));`, func() http.Handler {
		home := twoProjects(t)
		h := page(t, program, filepath.Join(home, "repos"))
		got(t, h, "/api/deleted-notes/apart") // which takes in every note first
		for _, at := range []string{"backlog/items/001-a.md", "specs/one"} {
			if err := os.RemoveAll(filepath.Join(home, "qbs-notes", "apart", filepath.FromSlash(at))); err != nil {
				t.Fatal(err)
			}
		}
		got(t, h, "/api/deleted-notes/apart")
		return h
	})
	if wrong != "" {
		t.Fatal(wrong)
	}
}

func TestAProjectThatNeverHadANoteIsNotSaidToHaveLostAny(t *testing.T) {
	home := twoProjects(t)
	writeFiles(t, home, map[string]string{
		"repos/new/src/main.go":              "package main\n",
		"qbs-notes/new/project.md":           "---\ncode: \"~/repos/new\"\nnotes: here\n---\n",
		"qbs-notes/new/backlog/items/.empty": "",
		"qbs-notes/new/memory/MEMORY.md":     "- nothing yet\n",
	})
	h := page(t, program, filepath.Join(home, "repos"))
	if said := got(t, h, "/api/deleted-notes/new"); strings.Contains(said, "MEMORY") { // which keeps a version of every file
		t.Fatal(said)
	}
	if said := got(t, h, "/api/overview"); !strings.Contains(said, `"lost":[]`) || !strings.Contains(said, `"name":"new"`) {
		t.Error(said)
	}
}

func TestNotesComeBackToTheNotesFolderAfterAllOfItsProjectWasDeleted(t *testing.T) {
	home := twoProjects(t)
	h := page(t, program, filepath.Join(home, "repos"))
	got(t, h, "/api/deleted-notes/apart") // which takes in every note first
	card, err := os.ReadFile(filepath.Join(home, "qbs-notes", "apart", "project.md"))
	if err != nil {
		t.Fatal(err)
	}
	// Its folders may still be there, empty.
	notes, err := filepath.Glob(filepath.Join(home, "qbs-notes", "apart", "*", "*"))
	if err != nil || len(notes) == 0 {
		t.Fatal(notes, err)
	}
	for _, at := range notes {
		if err := os.RemoveAll(at); err != nil {
			t.Fatal(err)
		}
	}
	got(t, h, "/api/deleted-notes/apart") // which looks at what is gone, as qbs does each minute
	if said := got(t, h, "/api/overview"); !strings.Contains(said, `"lost":["apart"]`) || !strings.Contains(said, `"name":"apart"`) {
		t.Errorf("with empty folders: %s", said)
	}
	if err := os.RemoveAll(filepath.Join(home, "qbs-notes", "apart")); err != nil {
		t.Fatal(err)
	}
	if said := got(t, h, "/api/overview"); !strings.Contains(said, `"lost":["apart"]`) {
		t.Error(said)
	}
	const spec = "specs/one/spec.md"
	back := map[string]string{"version": deletedIn(t, h, "apart", spec)}

	// The disk with the notes folder may not be connected.
	if err := os.Rename(filepath.Join(home, "qbs-notes"), filepath.Join(home, "away")); err != nil {
		t.Fatal(err)
	}
	if status, said := sent(t, h, "/api/bring-back/apart/"+spec, back); status == http.StatusOK || !strings.Contains(said, "is not there") {
		t.Errorf("without the notes folder: %d %s", status, said)
	}
	if err := os.Rename(filepath.Join(home, "away"), filepath.Join(home, "qbs-notes")); err != nil {
		t.Fatal(err)
	}

	if status, said := sent(t, h, "/api/bring-back/apart/"+spec, back); status != http.StatusOK {
		t.Fatalf("%d %s", status, said)
	}
	for path, want := range map[string]string{spec: "# Spec apart\n", "project.md": string(card)} {
		if text, err := os.ReadFile(filepath.Join(home, "qbs-notes", "apart", filepath.FromSlash(path))); string(text) != want {
			t.Errorf("%s is %q, %v", path, text, err)
		}
	}
	beside, _ := filepath.Glob(filepath.Join(home, "repos", "apart", ".[^g]*"))
	if len(beside) > 0 {
		t.Errorf("beside the code there is %q", beside)
	}
}

func TestVersionsAndNotesAreFoundAfterTheCodeFolderIsRenamed(t *testing.T) {
	home := twoProjects(t)
	h := page(t, program, filepath.Join(home, "repos"))
	for name, notes := range map[string]string{"beside": "repos/beside/.specs", "apart": "qbs-notes/apart/specs"} {
		got(t, h, "/api/deleted-notes/"+name)
		if err := os.Remove(filepath.Join(home, filepath.FromSlash(notes), "one", "spec.md")); err != nil {
			t.Fatal(err)
		}
		got(t, h, "/api/deleted-notes/"+name)
		if err := os.Rename(filepath.Join(home, "repos", name), filepath.Join(home, "repos", name+"-now")); err != nil {
			t.Fatal(err)
		}
		deletedIn(t, h, name+"-now", "specs/one/spec.md")
		if said := got(t, h, "/api/versions/"+name+"-now/backlog/items/001-a.md"); strings.Count(said, `"at"`) != 1 {
			t.Errorf("%s: %s", name, said)
		}
	}
	said := got(t, h, "/api/overview")
	for _, want := range []string{`"lost":[]`, "Plan beside", "Plan apart", `"project":"apart-now"`} {
		if !strings.Contains(said, want) {
			t.Errorf("no %s in %s", want, said)
		}
	}
}
