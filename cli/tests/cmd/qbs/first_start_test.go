package qbs_test

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
	"github.com/apourman/qbs/tools/testkit/sandboxes"
)

// ableProgram is qbs on a computer that can run sandboxes, whatever the one of the test can.
var ableProgram = sync.OnceValues(func() (string, error) {
	able := filepath.Join(temp, "able.go")
	if err := os.WriteFile(able, []byte("package data\n\nimport \"github.com/apourman/qbs/core/sandboxes/domain\"\n\nfunc lacks() domain.Lack { return \"\" }\n"), 0o600); err != nil {
		return "", err
	}
	asks := filepath.Join(source, "..", "..", "..", "..", "core", "sandboxes", "data", "lacks_"+runtime.GOOS+".go")
	return build(version, usual.url, taken, map[string]string{asks: able})
})

// Somebody who has never seen qbs opens it, signs in to Claude from the page and has a lane that
// answers. Sandboxes are there, since getting real ones takes minutes.
func TestTheFirstStart(t *testing.T) {
	t.Setenv("QBS_TEST_CHROME", browser.Find(t)) // before HOME changes
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	machine.Home(t, home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	sandboxes.StandIn(t, filepath.Join(home, ".qbs", "sandboxes"))
	folder := machine.Projects(t, nil)
	settings := func() string {
		data, _ := os.ReadFile(filepath.Join(home, ".config", "qbs", "settings.json"))
		return string(data)
	}
	const answer = `
		const link = () => new URL($('#open-sign-in').href).searchParams, come = code => fetch(link().get('redirect_uri') + '?state=' + link().get('state') + '&code=' + code, { mode:'no-cors' });
		const says = text => $('#first-page').textContent.includes(text);`

	wrong := browser.Play(t, answer+`
		await until('the first start by itself', () => $('h1').textContent === 'Welcome to qbs' && $('#get-ready'));
		check('nothing is asked for yet', $('#first-project').hidden && !$('#sign-in'));
		$('#code-here').click();
		f.contentWindow.dispatchEvent(new Event('focus'));
		await wait(300);
		check('the choice stays', $('#code-here').checked);`, func() http.Handler { return page(t, ableProgram, folder) })
	if wrong != "" {
		t.Error("before the press:", wrong)
	}
	if kept := settings(); kept != "" {
		t.Errorf("something was kept before the press: %s", kept)
	}

	wrong = browser.Play(t, answer+`
		await until('the first start again', () => $('#get-ready'));
		$('#code-here').click();
		$('#get-ready').click();
		await until('the sign-in', () => $('#sign-in') && !$('#sign-in').disabled);
		check('it says who keeps the sign-in', says('qbs never sees your password or a code'));
		check('it does not say how a Console account signs in', [...$$('#first-sign-in details')].some(d => d.textContent.includes('Console account') && d.querySelector('[data-copy="qbs workers sign-in --console"]')));
		$('#sign-in').click();
		await until('the link', () => $('#open-sign-in'));
		check('it opens beside this page', $('#open-sign-in').target === '_blank' && $('#open-sign-in').href.startsWith('https://claude.example/'));
		$('#stop-sign-in').click();
		await until('the end of it', () => $('#sign-in'));
		check('giving up is no mistake', !$('#first-sign-in .bad'));
		$('#sign-in').click();
		await until('another link', () => $('#open-sign-in'));
		await come('wrong');
		await until('that it did not work', () => says('You are not signed in yet.'));
		$('#sign-in').click();
		await until('a third one', () => $('#open-sign-in'));
		await come('right');
		await until('that it did', () => says('You are signed in'));

		type($('#first-project [name=name]'), 'Recipe box');
		type($('#first-project [name=about]'), 'Keeps our recipes.');
		type($('#first-project [name=author-name]'), 'Sam <b>');
		type($('#first-project [name=author-email]'), 'sam@example.com');
		$('#make-first').click();
		await until('what is wrong with the name', () => $('#first-refusal').textContent.includes('without < or >'));
		type($('#first-project [name=author-name]'), 'Sam');
		$('#make-first').click();
		await until('its lane', () => $('qbs-chat') && f.contentWindow.location.search === '?page=chat&project=recipe-box' || f.contentWindow.location.search === '?project=recipe-box&page=chat');
		const box = $('qbs-chat textarea');
		type(box, '!say Good morning.');
		$('qbs-chat form').requestSubmit();
		await until('its answer', () => $('qbs-chat').textContent.includes('Good morning.') && !$('qbs-chat .halt'));`, func() http.Handler { return page(t, ableProgram, folder) })
	if wrong != "" {
		t.Error("from the press to the lane:", wrong)
	}
	if kept := settings(); !strings.Contains(kept, `"firstStart": "over"`) || !strings.Contains(kept, `"code": "here"`) {
		t.Errorf("the settings are %s", kept)
	}
	if by := gitSays(t, filepath.Join(folder, "recipe-box"), "log", "--format=%an %ae"); by != "Sam sam@example.com" {
		t.Errorf("the first commit is by %s", by)
	}

	wrong = browser.Play(t, `
		await until('the workshop', () => $('.lane'));
		await wait(500);
		check('the first start is over', !$('#first-page'));
		f.src = '/?page=setup'; await new Promise(r => { f.onload = r; });
		await until('the sign-in on Setup', () => $('#setup').textContent.includes('You signed in just now'));`, func() http.Handler { return page(t, ableProgram, folder) })
	if wrong != "" {
		t.Error("afterwards:", wrong)
	}

	// A sign-in that nobody answers does not outlive qbs, with its sandbox.
	qbs := startServing(t, ableProgram, folder)
	served, err := qbs.letIn()
	if err != nil {
		t.Fatal(err)
	}
	machine.Request(served, "POST", "http://localhost/api/sign-in", "{}")
	if !machine.Until(func() bool {
		return strings.Contains(machine.Request(served, "GET", "http://localhost/api/sign-in", "").Body.String(), "https://claude.example/")
	}) {
		t.Error("the link did not come")
	}
	qbs.stop(t)
	if _, err := os.Stat(filepath.Join(home, ".qbs", "sandboxes", "boxes", "qbs-sign-in")); err == nil {
		t.Error("the sandbox to sign in is still there")
	}
}
