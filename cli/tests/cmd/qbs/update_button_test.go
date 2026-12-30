package qbs_test

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// pressing is what the page says of an update. heard is what a screen reader was given.
const pressing = checking + `const update = () => $('#update'), after = () => $('#afterwards')?.textContent, doing = () => $('#doing')?.textContent, over = () => $('#updated')?.textContent;
	const told = () => $$('.updated li').map(li => li.textContent), rows = () => $$('#versions').length && [...$('#versions').closest('section').querySelectorAll('.con')].map(c => c.textContent).join('|');
	const heard = [], listen = () => new f.contentWindow.MutationObserver(() => heard.push($('#said').textContent)).observe($('#said'), { childList:true });
	const same = (what, got, want) => check(what + ': ' + JSON.stringify(got), JSON.stringify(got) === JSON.stringify(want));
	const post = version => fetch('/api/update', { method:'POST', headers:{ 'content-type':'application/json' }, body:JSON.stringify({ version }) });
`

// sending counts the files that release sends, and holds back those whose name has held in
// it until next.
type sending struct {
	mu    sync.Mutex
	names []string
	held  string
	next  chan struct{}
}

func watch(release *machine.Release, held string) *sending {
	s := &sending{held: held, next: make(chan struct{})}
	release.Sending = func(name string) {
		s.mu.Lock()
		s.names = append(s.names, name)
		s.mu.Unlock()
		if held != "" && strings.HasPrefix(name, held) {
			<-s.next
		}
	}
	return s
}

func (s *sending) count(prefix string) (n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range s.names {
		if strings.HasPrefix(name, prefix) {
			n++
		}
	}
	return n
}

const qbsFile, windowFile = "qbs_", "qbs-window_"

func TestOnePressUpdatesEveryPartToTheReleaseThatThePageShows(t *testing.T) {
	var (
		s    synced
		qbs  installed
		own  ownWindow
		sent *sending
		now  string
	)
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() === 'Update unfinished');
		$('#version').click();
		await until('the unfinished part', () => rows().includes('Older than qbs'));
		await click();
		same('before the press', after(), 'Updates everything to 1.3.0. Stop qbs in its terminal and start it again afterwards to finish.');
		check('a black button', update().tagName === 'BUTTON' && f.contentWindow.getComputedStyle(update()).backgroundColor === 'rgb(31, 39, 48)' && update().getAttribute('aria-describedby') === 'afterwards');
		await fetch('/test/later');

		listen();
		update().focus();
		update().click();
		update().click();
		await until('qbs is named', () => doing() === 'Updating qbs to 1.3.0…');
		check('the button keeps the focus, and does nothing', f.contentDocument.activeElement === update() && update().getAttribute('aria-disabled') === 'true' && $('.updates .spin'));
		await post('1.3.0');
		f.contentWindow.location.reload();
		await wait(50);
		await until('it goes on after a reload', () => doing() === 'Updating qbs to 1.3.0…');
		check('the rest of the page stays: ' + line(), line() === 'Version 1.2.3');
		listen();

		await fetch('/test/next');
		await until('the window is named', () => doing() === 'Updating the Windows window…');
		comeBack();
		await wait(300);
		check('nobody is sent away meanwhile: ' + line(), line() === 'Version 1.2.3' && rows().startsWith('App1.2.3 · Current'));
		await fetch('/test/next');
		await until('the end', over);
		const lines = ['updated qbs to 1.3.0', 'updated the Windows window', 'updated the skills. ponytail was not updated because you changed it. qbs sync asks before it replaces what you changed', 'updated the agents', 'updated the shared instructions'];
		const almost = 'Almost done. Stop qbs in its terminal and start it again to finish.';
		same('the end', over(), almost);
		same('a line for each part', told(), lines);
		check('with a tick', $('#updated svg') && !$('.updated .bad'));
		check('nothing is left to press', !update() && !copies());
		check('what is new stays until it runs: ' + box().textContent, $('.new b')?.textContent === 'New in 1.3.0' && says() === 'Last checked today.');
		same('and the line', line(), '1.3.0 is installed. Stop qbs in its terminal and start it again to finish updating.');
		for (const step of ['Updating qbs to 1.3.0…', 'Updating the Windows window…', almost + '\n' + lines.join('\n')]) check('a screen reader hears ' + step + ', of ' + JSON.stringify(heard), heard.includes(step));

		f.contentWindow.location.reload();
		await wait(50);
		await until('how it ended is still there after a reload', () => over() === almost && told().length === 5);
		check('which is no news to a screen reader', !$('#said').textContent);
		await fetch('/test/restart');
		f.contentWindow.location.reload();
		await wait(50);
		await until('the new version', () => line() === 'Version 1.3.0' && rows());
		await until('each row', () => rows() === 'App1.3.0 · Current|Windows window1.3.0 · Current|SkillsCurrentponytail was not updated because you changed it.');
		check('nothing more', !over() && !update() && !$('.new'));`, func() http.Handler {
		c := newComputer(t)
		standInWSL(t, "nat")
		own = standInWindows(t).ownWindow(t)
		own.put("an earlier window")
		s = newSynced(t, c.Path("."))
		s.sync("")
		s.add(".claude/skills/ponytail/SKILL.md", "My own line.\n")
		release := publishNewest(t)
		_, now = holdWindow(release, newest)
		sent = watch(release, "qbs")
		qbs = install(t, version)
		h := page(t, qbs.bin, c.Path("repos"))
		h = does(h, "/test/later", func() { release.Later = "1.4.0" })
		h = does(h, "/test/next", func() { sent.next <- struct{}{} })
		return does(h, "/test/restart", restarts(t))
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	qbs.is(newest)
	own.holds(now)
	s.marked(true, append(wizards, others...)...)
	if n, windows := sent.count(qbsFile), sent.count(windowFile); n != 1 || windows != 1 {
		t.Errorf("three presses downloaded qbs %d times and its window %d times", n, windows)
	}
}

func TestOnePressAndOneClickOnTheIconBringTheNewVersion(t *testing.T) {
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() === 'Version 1.2.3');
		$('#version').click();
		await until('the check', button);
		await click();
		same('before the press', after(), 'Updates everything to 1.3.0. Click the qbs icon afterwards to finish.');
		update().click();
		await until('the end', over);
		same('the end', over(), 'Almost done. Click the qbs icon to finish.');
		await fetch('/test/click');
		f.contentWindow.location.reload();
		await wait(50);
		await until('the new version', () => line() === 'Version 1.3.0');`, func() http.Handler {
		c := newComputer(t)
		publishNewest(t)
		h, click := fromIcon(t, install(t, version), c.Path("repos"))
		return does(h, "/test/click", click)
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestOnePressFinishesWhatIsBehindAndWaitsForAProject(t *testing.T) {
	var (
		github *machine.Release
		sent   *sending
		own    ownWindow

		made    = make(chan struct{})
		project string
	)
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() === 'Update unfinished');
		$('#version').click();
		await until('both parts', () => after() === 'Updates the Windows window and the skills.' && $('#code-server'));
		check('without a check: ' + says(), says() === 'Not checked' && !box().querySelector('.new'));

		listen();
		update().focus();
		await fetch('/test/project');
		update().click();
		await until('it waits', () => doing() === 'Waiting for qbs to finish something else, such as making a project…');
		await wait(1000);
		check('and goes on waiting: ' + rows(), doing().startsWith('Waiting') && heard.includes(doing()) && rows().includes('Older than qbs'));
		await fetch('/test/go-on');
		await until('the end', over);
		same('the end', over(), 'The update is done.');
		same('each part', told(), ['updated the Windows window', 'updated the skills', 'the agents were up to date', 'the shared instructions were up to date']);
		await until('the rows', () => rows() === 'App1.2.3 · Current|Windows window1.2.3 · Current|SkillsCurrent');
		check('nothing is left: ' + line(), line() === 'Version 1.2.3' && !update());
		check('the focus went on to the end', f.contentDocument.activeElement === $('#updated'));`, func() http.Handler {
		c := newComputer(t)
		standInWSL(t, "nat")
		own = standInWindows(t).ownWindow(t)
		own.put("an earlier window")
		s := newSynced(t, c.Path("."))
		s.sync("")
		s.earlier("wizard")
		github = machine.Releases(t, version, map[string]string{})
		holdWindow(github, version)
		sent = watch(github, "")
		// The project waits at its Forgejo.
		asked, goOn := make(chan struct{}), make(chan struct{})
		usual.serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method+" "+r.URL.Path == "POST /api/v1/user/repos" {
				close(asked)
				<-goOn
			}
			c.ServeHTTP(w, r)
		}))
		way := page(t, install(t, version).bin, c.Path("repos"))
		h := does(way, "/test/project", func() {
			go func() {
				defer close(made)
				project = machine.Request(way, "POST", "http://localhost/api/projects", recipeBox).Body.String()
			}()
			<-asked
		})
		return does(h, "/test/go-on", func() { close(goOn) })
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	if <-made; !strings.Contains(project, `{"project":"recipe-box"}`) {
		t.Errorf("the project is not whole: %s", project)
	}
	own.holds("the window of " + version)
	if len(github.Asked) != 0 || sent.count(qbsFile) != 0 {
		t.Errorf("it asked for the latest release %d times, and for qbs %d times", len(github.Asked), sent.count(qbsFile))
	}
}

func TestPressingAgainFinishesWhatFailed(t *testing.T) {
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() !== '');
		$('#version').click();
		await until('the check', button);
		await click();
		const failed = 'Not everything is updated. Press Update again to finish.';
		const press = async () => { update().focus(); update().click(); await until('the end', () => over() && !doing()); };

		await fetch('/test/offline');
		await press();
		same('offline', [over(), ...told()], [failed, 'could not update qbs: qbs could not reach GitHub. Check your internet connection and try again.']);
		check('with a triangle, and the button', $('#updated.bad') && !$('#updated svg') && f.contentDocument.activeElement === update() && after().startsWith('Updates everything to 1.3.0.'));

		await fetch('/test/online');
		await press();
		same('the window fails', [over(), told()[0], ...told().slice(2)], [failed, 'updated qbs to 1.3.0', 'updated the skills', 'updated the agents', 'updated the shared instructions']);
		check('and says why: ' + told()[1], told()[1].startsWith('could not update the Windows window: ') && told()[1].includes('404'));
		same('what is left', after(), 'Updates the Windows window. Stop qbs in its terminal and start it again afterwards to finish.');

		await fetch('/test/window');
		await press();
		same('the end', [over(), ...told()], ['Almost done. Stop qbs in its terminal and start it again to finish.', 'updated the Windows window', 'the skills were up to date', 'the agents were up to date', 'the shared instructions were up to date']);
		check('nothing is left', !update());`, func() http.Handler {
		c := newComputer(t)
		standInWSL(t, "nat")
		standInWindows(t).ownWindow(t).put("an earlier window")
		s := newSynced(t, c.Path("."))
		s.sync("")
		release := publishNewest(t)
		h := page(t, install(t, version).bin, c.Path("repos"))
		h = does(h, "/test/offline", func() { release.Offline = true })
		h = does(h, "/test/online", func() { release.Offline = false })
		return does(h, "/test/window", func() {
			clear(release.Files) // qbs is there already, and not downloaded again
			holdWindow(release, newest)
		})
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestWhereQbsMayNotReplaceItselfThePageHasTheCommand(t *testing.T) {
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("no folder is closed to this user")
	}
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() === 'Update unfinished');
		$('#version').click();
		await until('the command of the row', () => rows().includes('Older than qbsqbs updateCopy'));
		check('no button', !update());
		await click();
		await until('the command for qbs', () => $('#copy-update')?.dataset.copy === 'sudo qbs update');
		check('no button now', !update() && box().textContent.includes('qbs may not replace itself in its folder. Run this in a terminal.'));`, func() http.Handler {
		c := newComputer(t)
		s := newSynced(t, c.Path("."))
		s.sync("")
		s.earlier("wizard")
		publishNewest(t)
		qbs := install(t, version)
		if err := os.Chmod(filepath.Dir(qbs.path), 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Dir(qbs.path), 0o755) })
		return page(t, qbs.bin, c.Path("repos"))
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestOnWindowsThePageLeadsToTheRelease(t *testing.T) {
	wrong := browser.Play(t, pressing+`
		await until('the version', () => $('#version') && !$('#version').hidden);
		$('#version').click();
		await until('the release', () => $('.new a')?.href === 'https://github.com/apourman/qbs/releases/tag/v1.3.0');
		check('neither a button nor a command: ' + box().textContent, !update() && !copies() && $('.new').nextElementSibling.textContent === 'To update, download the new version there.');`, func() http.Handler {
		c := newComputer(t)
		h := page(t, program, c.Path("repos"))
		// What qbs answers on Windows.
		for path, says := range map[string]string{
			"/api/update":       `{"button":false,"busy":false,"doing":"","ended":null,"refusal":"","lines":[],"failed":false}`,
			"/api/update-check": `{"at":"2026-12-29T10:00:00Z","latest":"1.3.0","newer":true,"news":[],"page":"https://github.com/apourman/qbs/releases/tag/v1.3.0","command":""}`,
		} {
			h = instead(h, path, says)
		}
		return h
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

// instead has the page get says from path.
func instead(page http.Handler, path, says string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == path {
			_, _ = w.Write([]byte(says))
			return
		}
		page.ServeHTTP(w, r)
	})
}

func TestOnlyALetInBrowserCanInstallOnlyWhatWasFound(t *testing.T) {
	c := newComputer(t)
	newSynced(t, c.Path("."))
	release := publishNewest(t)
	sent := watch(release, "")
	qbs := install(t, version)
	serving := startServing(t, qbs.bin, c.Path("repos"))
	b := serving.Browser()
	post := func(b *http.Client, path, kind, body string) int {
		t.Helper()
		res, err := b.Post("http://qbs.localhost:"+serving.port()+path, kind, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	// ended waits for an update, and returns what the page is told of it.
	ended := func() (said string) {
		t.Helper()
		for range 500 {
			if _, said, _ = serving.Get(b, "/api/update"); !strings.Contains(said, `"ended":null`) {
				return said
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("it does not end: %s", said)
		return ""
	}
	const update, json, found = "/api/update", "application/json", `{"version":"1.3.0"}`
	if status := post(b, update, json, found); status != http.StatusForbidden {
		t.Errorf("a browser that was not let in: %d", status)
	}
	serving.Get(b, serving.Opened)
	if status := post(b, update, "text/plain", found); status != http.StatusUnsupportedMediaType {
		t.Errorf("what another website can send: %d", status)
	}
	if _, said, _ := serving.Get(b, update); !strings.Contains(said, `"busy":false`) || !strings.Contains(said, `"ended":null`) {
		t.Errorf("one of them started an update: %s", said)
	}
	refused := func(why, body string) {
		t.Helper()
		if status := post(b, update, json, body); status != http.StatusOK {
			t.Fatalf("%s: %d", why, status)
		}
		if said := ended(); !strings.Contains(said, `"refusal":"This is not the release that qbs found last.`) {
			t.Errorf("%s: %s", why, said)
		}
	}
	refused("before any check", found)
	post(b, "/api/update-check", json, "{}")
	refused("another version", `{"version":"1.2.2"}`)
	refused("no version", `{"version":"../1.3.0"}`)
	qbs.is(version)
	if n := sent.count(""); n != 0 {
		t.Errorf("it downloaded %q", sent.names)
	}
}

// A click on the icon stops the old qbs when the new file is there, which is before the update
// is done.
func TestAnUpdateIsFinishedBeforeQbsStops(t *testing.T) {
	c := newComputer(t)
	standInWSL(t, "nat")
	own := standInWindows(t).ownWindow(t)
	own.put("an earlier window")
	s := newSynced(t, c.Path("."))
	s.sync("")
	release := publishNewest(t)
	_, window := holdWindow(release, newest)
	sent := watch(release, windowFile)
	qbs := install(t, version)
	serving := startServing(t, qbs.bin, c.Path("repos"))
	b := serving.Browser()
	serving.Get(b, serving.Opened)
	for _, ask := range [][2]string{{"/api/update-check", "{}"}, {"/api/update", `{"version":"1.3.0"}`}} {
		res, err := b.Post("http://qbs.localhost:"+serving.port()+ask[0], "application/json", strings.NewReader(ask[1]))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	for range 500 {
		if sent.count(windowFile) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	qbs.is(newest)
	if err := (overviewfiles.Instances{Key: serving.key}).Stop(serving.port()); err != nil {
		t.Fatal(err)
	}
	s.marked(false, wizards...)
	sent.next <- struct{}{}
	serving.ends(t)
	own.holds(window)
	s.marked(true, slices.Concat(wizards, others)...)
}
