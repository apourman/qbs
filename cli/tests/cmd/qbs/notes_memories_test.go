package qbs_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
)

// rememberApart puts a memory about the project apart where Claude keeps it by itself.
func rememberApart(t *testing.T, home string) (own string) {
	t.Helper()
	dashed := regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(filepath.Join(home, "repos", "apart"), "-")
	own = filepath.Join(home, ".claude", "projects", dashed, "memory")
	writeFiles(t, own, map[string]string{"tabs.md": "---\ndescription: Uses tabs\n---\nAlways.\n"})
	return own
}

func TestMemoriesMoveInTheTerminal(t *testing.T) {
	home := twoProjects(t)
	own := rememberApart(t, home)
	repo, with := filepath.Join(home, "repos", "apart"), filepath.Join(home, "qbs-notes", "apart", "memory")
	settings := filepath.Join(repo, ".claude", "settings.local.json")
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := runQbs(filepath.Join(home, "trees", "apart"), append([]string{"notes", "move", "memory"}, args...), nil, &out, &out)
		return out.String(), err
	}
	says := func(args []string, wants ...string) {
		t.Helper()
		got, err := run(args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%v: %q is not in %s", args, want, got)
			}
		}
	}
	says(nil, "in "+own+", 1 file", "To copy to "+with, settings+", a new file", `"autoMemoryDirectory": `, "Nothing was changed.")
	if _, err := os.Stat(settings); err == nil {
		t.Error("looking changed the settings")
	}
	says([]string{"--apply"}, "with its notes now: "+with, "Copied and compared: 1 file.", settings)
	says(nil, "with its notes: "+with, "The old ones are still there too, 1 file", "memory --back", "memory --delete-old")
	says([]string{"--delete-old"}, "The old folder is deleted, with 1 file.")
	says([]string{"--back"}, "Claude's settings are as they were.", own)
	if _, err := os.Stat(filepath.Join(own, "tabs.md")); err != nil {
		t.Error("the memory did not come back:", err)
	}
	if _, err := os.Stat(filepath.Dir(settings)); err == nil {
		t.Error("the settings are still there")
	}
	for _, args := range [][]string{{"--back"}, {"--delete-old"}, {"now"}} {
		if got, err := run(args...); err == nil {
			t.Errorf("%v did something: %s", args, got)
		}
	}
}

func TestMemoriesOnTheProjectsPage(t *testing.T) {
	home, own := "", ""
	wrong := browser.Play(t, writer+`
		const told = () => $('#memory-said')?.textContent ?? '';
		await visit('/?project=beside');
		await until('its notes', () => $('#move-notes'));
		check('nothing to do while the notes are with the code', !$('#keep-memories'));
		await visit('/?project=apart');
		(await until('the way to keep them', () => $('#keep-memories'))).click();
		const ask = $('#ask').textContent;
		check('it says what it changes', ['.claude/projects/', '~/qbs-notes/apart/memory', '1 file', '~/repos/apart/.claude/settings.local.json, a new file', '"autoMemoryDirectory": "'].every(t => ask.includes(t)));
		$('#ask-cancel').click();
		$('#keep-memories').click();
		$('#ask form').requestSubmit();
		await until('Done', () => !$('#ask').open && $('#delete-memories') && told().includes('compared 1 file, and all are the same'));
		await until('the memory', () => $('#lists').textContent.includes('Uses tabs'));

		await visit('/?project=apart&open=apart/memory/tabs.md');
		(await until('its text', () => $('#edit-note'))).click(); await editor();
		write('Never spaces.'); save();
		await until('it is saved', () => said().startsWith('Saved'));
		await visit('/?project=apart');
		await fetch('/older');
		await visit('/?project=apart');
		(await until('what an old session wrote', () => $('#bring-memories'))).click();
		await until('it came', () => told().includes('Added.') && !$('#bring-memories'));
		$('#delete-memories').click();
		$('#ask form').requestSubmit();
		await until('deleted', () => told() === 'The old ones are deleted.' && !$('#delete-memories'));
		$('#old-memories').click();
		$('#ask form').requestSubmit();
		await until('back', () => told().includes('settings are as they were') && $('#keep-memories'));`, func() http.Handler {
		home = twoProjects(t)
		own = rememberApart(t, home)
		h := page(t, program, filepath.Join(home, "repos"))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/older" {
				writeFiles(t, own, map[string]string{"late.md": "Late\n"})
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
	for name, want := range map[string]string{"tabs.md": "Never spaces.", "late.md": "Late"} {
		if text, err := os.ReadFile(filepath.Join(own, name)); err != nil || !strings.Contains(string(text), want) {
			t.Errorf("%s is not where Claude keeps it again: %q, %v", name, text, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "repos", "apart", ".claude")); err == nil {
		t.Error("the settings are still there")
	}
}
