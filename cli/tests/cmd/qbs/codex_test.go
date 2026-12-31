package qbs_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func signedInToCodex(t *testing.T) {
	t.Helper()
	var said bytes.Buffer
	if err := runQbs("", []string{"workers", "sign-in", "codex"}, strings.NewReader("right\n"), &said, &said); err != nil || !strings.Contains(said.String(), "You are signed in, for the workers of every project.") {
		t.Fatalf("signing in to Codex: %v, %s", err, &said)
	}
}

func TestTheUserPicksWhoBuildsAnItem(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "!run echo crane >>main.txt\n" + `!report {"summary": "There is a crane.", "checked": ["It lifts"], "left": []}`})
	const offers = `const offers = () => [...$('qbs-worker select').options].map(o => o.textContent);
		await until('a button', () => says('Give it to a worker'));`
	open(t, folder, "001-crane", offers+`
		check('it offers ' + offers(), offers()[0] === 'Claude, its usual model' && offers().includes('Claude Haiku: small, clear changes') && !offers().some(o => o.includes('Codex')));`)
	if err := runQbs("", []string{"workers", "sign-in", "gemini"}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "no agent called gemini") {
		t.Errorf("signing in to an agent that there is not: %v", err)
	}
	signedInToCodex(t)
	open(t, folder, "001-crane", offers+`
		const select = $('qbs-worker select');
		check('it offers ' + offers(), offers().includes('Codex GPT-6.2 Sol: most work'));
		select.focus(); select.value = 'gpt-6.2-sol'; select.dispatchEvent(new f.contentWindow.Event('change', { bubbles: true }));
		await until('who builds it', () => says('Codex builds it in a sandbox'));
		check('the choice does not stay', $('qbs-worker select').value === 'gpt-6.2-sol' && f.contentDocument.activeElement === $('qbs-worker select'));
		press('Give it to a worker');
		await until('the work', () => says('Ready to bring in'));
		check('it does not say who built it: ' + box().textContent, says('Codex GPT-6.2 Sol, ') && says('20k tokens') && says('GPT-6.2 Sol: 2.4k in') && says('Codex is at work') && says('Ran echo crane'));
		press('Bring it into the project');
		await until('it to be done', () => status() === 'done');`)
	if by := gitSays(t, folder+"/harbor", "log", "-1", "--format=%b"); !strings.Contains(by, "(Codex)") {
		t.Errorf("the history says %q", by)
	}
}

// octo is signed in to a made-up GitHub, so that Setup asks nobody on the internet.
func octo(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	machine.Script(t, filepath.Join(bin, "gh"), "#!/bin/sh\necho octo\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestSetupSaysWhoIsSignedInAndTheChatCanTakeThem(t *testing.T) {
	folder := harbor(t, map[string]string{"001-crane": "A crane."})
	octo(t)
	setup := func(script string) {
		t.Helper()
		if wrong := browser.Play(t, `f.src = '/?page=setup'; await new Promise(r => { f.onload = r; });
			const row = name => [...$$('#setup .con')].find(c => c.querySelector('b')?.textContent.trim() === name)?.textContent ?? '';
			await until('both agents', () => row('Claude') && row('Codex'));`+script, func() http.Handler { return page(t, program, folder) }); wrong != "" {
			t.Error(wrong)
		}
	}
	setup(`check('Claude: ' + row('Claude'), row('Claude').includes('Sign in to Claude'));
		check('Codex: ' + row('Codex'), row('Codex').includes('Not needed') && row('Codex').includes('OpenAI’s own page') && row('Codex').includes('Sign in to Codex'));`)
	signedIn(t)
	signedInToCodex(t)
	setup(`check('Claude: ' + row('Claude'), row('Claude').includes('You signed in just now'));
		check('Codex: ' + row('Codex'), row('Codex').includes('You signed in just now') && row('Codex').includes('Sign in again'));`)
	chat(t, folder, `
		say(0);
		await until('the end of the worker', () => says('Finished: Paint the mast'));
		await until('who it was', () => aside().includes('Codex GPT-6 Luna'));`,
		use("start_worker", "title", "Paint the mast", "task", "!run echo red >mast.txt\n!report {\"summary\": \"Red.\", \"left\": []}", "model", "gpt-6-luna"))
}
