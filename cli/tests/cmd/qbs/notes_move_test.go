package qbs_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
)

func TestNotesMoveInTheTerminal(t *testing.T) {
	home := twoProjects(t)
	repo, moved := filepath.Join(home, "repos", "beside"), filepath.Join(home, "qbs-notes", "beside")
	run := func(args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if err := runQbs(filepath.Join(home, "trees", "beside"), append([]string{"notes"}, args...), nil, &out, &errs); err != nil || errs.Len() > 0 {
			t.Fatalf("qbs notes %v: %q, %v", args, errs.String(), err)
		}
		return out.String()
	}
	says := func(got string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%q is not in %s", want, got)
			}
		}
	}
	old := filepath.Join(repo, ".backlog")

	says(run("move"), "To copy to "+moved+", 2 files, 0.1 KB:", "  "+old+"\n", "A session seems to work in this project now", "Nothing was moved.")
	if run() != repo+"\n" {
		t.Error("looking moved them")
	}
	says(run("move", "--apply"), "Compared 2 files, dates included: all are the same.", moved, "qbs notes move --delete-old")
	if at := run("backlog"); at != filepath.Join(moved, "backlog")+"\n" {
		t.Errorf("the backlog is in %s", at)
	}
	says(run("move"), "The old ones are still there too", "qbs notes move --back")
	writeFiles(t, moved, map[string]string{"research/new.md": "# New\n"})
	says(run("move", "--back"), "uses its old folder again", "1 file written since the move came along.")
	if at := run("research"); at != filepath.Join(repo, ".research")+"\n" {
		t.Errorf("the research is in %s", at)
	}

	run("move", "--apply")
	if err := os.Remove(filepath.Join(moved, "research", "new.md")); err != nil {
		t.Fatal(err)
	}
	says(run("move"), "Not in the notes folder any more.", "  research/new.md\n")
	if err := runQbs(repo, []string{"notes", "move", "--delete-old"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "gone for good: research/new.md.") {
		t.Errorf("deleting what only the old folder has: %v", err)
	}
	says(run("move", "--delete-old", "--with-missing"), "The old folder is deleted, with 3 files.")
	if left, _ := filepath.Glob(filepath.Join(repo, ".[^g]*")); len(left) > 0 {
		t.Errorf("still in the code folder: %v", left)
	}
	says(run("move"), "in the notes folder already: "+moved)
	for _, args := range [][]string{{"--apply"}, {"--back"}, {"--delete-old"}, {"--apply", "--back"}, {"now"}} {
		if err := runQbs(repo, append([]string{"notes", "move"}, args...), nil, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Errorf("qbs notes move %v did something", args)
		}
	}
}

func TestNotesMoveOnTheProjectsPage(t *testing.T) {
	var home string
	wrong := browser.Play(t, `
		const said = () => $('#move-said')?.textContent ?? '';
		const visit = async path => { const old = f.contentDocument; f.contentWindow.location.href = path; await until('another page', () => f.contentDocument !== old && f.contentDocument.readyState === 'complete' && $('#nav button')); };
		await visit('/?project=apart');
		await until('where its notes are', () => $('.kv').textContent.includes('qbs-notes'));
		await visit('/?project=beside');
		(await until('the way to move', () => $('#move-notes'))).click();
		const ask = $('#ask').textContent;
		check('it says what, where from and where to', ['~/repos/beside/.backlog', '~/repos/beside/.specs', '~/qbs-notes/beside', '2 files, less than 1 KB'].every(t => ask.includes(t)));
		check('it says that a session works there', ask.includes('A session seems to work in this project now'));
		$('#ask form').requestSubmit();
		await until('Moved', () => !$('#ask').open && $('#delete-old') && said().includes('compared 2 files, dates included, and all are the same'));
		check('the notes are in the notes folder', $('.kv').textContent.includes('~/qbs-notes/beside') && !$('#move-notes'));
		check('they still show', $('#lists').textContent.includes('Plan beside') && $('#lists').textContent.includes('Spec beside'));

		await fetch('/older');
		await visit('/?project=beside');
		await until('what an older qbs wrote', () => $('.moved')?.textContent.includes('Written there since the move: research/late.md'));
		$('#move-back').click();
		await until('back', () => said().includes('uses its old folder again') && $('#move-notes'));

		$('#move-notes').click();
		$('#ask form').requestSubmit();
		(await until('the old notes', () => $('#delete-old'))).click();
		check('it asks first', $('#ask').open && $('#ask').textContent.includes('you cannot go back'));
		$('#ask-cancel').click();
		check('a no deletes nothing', !$('#ask').open && $('#delete-old'));
		$('#delete-old').click();
		$('#ask form').requestSubmit();
		await until('deleted', () => said() === 'The old notes are deleted.' && !$('#delete-old'));`, func() http.Handler {
		home = twoProjects(t)
		h := page(t, program, filepath.Join(home, "repos"))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/older" {
				writeFiles(t, home, map[string]string{"repos/beside/.research/late.md": "# Late\n"})
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	if home == "" {
		return
	}
	if left, _ := filepath.Glob(filepath.Join(home, "repos", "beside", ".[^g]*")); len(left) > 0 {
		t.Errorf("still in the code folder: %v", left)
	}
	if text, err := os.ReadFile(filepath.Join(home, "qbs-notes", "beside", "research", "late.md")); err != nil || string(text) != "# Late\n" {
		t.Errorf("what the older qbs wrote: %q, %v", text, err)
	}
}
