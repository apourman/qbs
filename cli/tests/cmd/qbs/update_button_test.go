package qbs_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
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
	const back = () => $('#back:not([hidden])')?.textContent, at = () => f.contentWindow.location.pathname + f.contentWindow.location.search, goOn = () => $('#go-on');
	const then = ' Then qbs restarts, and this page comes back.';
	// The Update button comes with what qbs says of updating, which the page asks for on its own.
	const offer = () => until('the update button', update);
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
		await click(); await offer();
		same('before the press', after(), 'Updates everything to 1.3.0.' + then);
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
		await until('it comes back', () => back() === 'Updated to 1.3.0.');
		check('with a tick, on the same page: ' + at(), $('#back svg') && at() === '/?page=setup');
		await until('the new version', () => line() === 'Version 1.3.0' && rows());
		await until('each row', () => rows() === 'App1.3.0 · Current|Windows window1.3.0 · Current|SkillsCurrentponytail was not updated because you changed it.');
		check('where the button was', f.contentDocument.activeElement === $('#versions'));
		for (const step of ['Updating qbs to 1.3.0…', 'Updating the Windows window…', 'Restarting qbs…']) check('a screen reader hears ' + step + ', of ' + JSON.stringify(heard), heard.includes(step));
		same('and hears', $('#said').textContent, 'Updated to 1.3.0.');
		check('nothing is left to press', !over() && !update() && !goOn() && !$('.new'));
		f.contentWindow.location.reload();
		await wait(50);
		await until('the page again', () => line() === 'Version 1.3.0' && rows());
		await wait(300);
		check('it says so once', !back() && !$('#said').textContent);
		check('nothing more', !over() && !update() && !$('.new'));`, func() http.Handler {
		c := newComputer(t)
		qbs = install(t, version)
		own = qbs.window(t)
		own.put("an earlier window")
		s = newSynced(t, c.Path("."))
		s.sync("")
		s.add(".claude/skills/ponytail/SKILL.md", "My own line.\n")
		release := publishNewest(t)
		_, now = holdWindow(release, newest)
		sent = watch(release, "qbs")
		h := page(t, qbs.bin, c.Path("repos"))
		h = does(h, "/test/later", func() { release.Later = "1.4.0" })
		return does(h, "/test/next", func() { sent.next <- struct{}{} })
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

// The user goes elsewhere meanwhile, and the icon started qbs.
func TestOnePressBringsBackThePageWhereTheUserIs(t *testing.T) {
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() === 'Version 1.2.3');
		$('#version').click();
		await until('the check', button);
		await click(); await offer();
		same('before the press', after(), 'Updates everything to 1.3.0.' + then);
		update().click();
		$('#new').click();
		await until('another page', () => $('#form [name=name]'));
		const lines = []; new f.contentWindow.MutationObserver(() => lines.push(line())).observe($('#version'), { childList:true, characterData:true, subtree:true });
		type($('#form [name=name]'), 'Recipe box');
		await until('it comes back', () => back() === 'Updated to 1.3.0.' && line() === 'Version 1.3.0');
		check('there: ' + at(), at() === '/?page=new');
		check('it said there what it did: ' + lines, lines.includes('Restarting qbs…'));
		same('with what was typed', $('#form [name=name]').value, 'Recipe box');
		$('[data-to=setup]').click();
		await until('it is not said on the next page', () => rows() && !back());`, func() http.Handler {
		c := newComputer(t)
		publishNewest(t)
		h, _ := fromIcon(t, install(t, version), c.Path("repos"))
		return h
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
	if runtime.GOOS == "windows" {
		return // qbs's own window asked, as fromIcon has it, and qbs opens none
	}
	opened, err := exec.LookPath("google-chrome")
	if err != nil {
		t.Fatal(err)
	}
	if windows, err := os.ReadFile(opened + ".log"); err != nil || strings.Count(string(windows), "--app=") != 1 {
		t.Errorf("not one window was opened: %s, %v", windows, err)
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
		await until('both parts', () => after() === 'Updates the Windows window and the skills.' && says() && $('#code-server'));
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
		qbs := install(t, version)
		own = qbs.window(t)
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
		way := page(t, qbs.bin, c.Path("repos"))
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
		t.Fatal("wrong:", wrong)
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
		await click(); await offer();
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
		same('what is left', after(), 'Updates the Windows window.' + then);
		check('the page waits, so that it can be read: ' + line(), goOn().textContent === 'Go on to 1.3.0' && line().startsWith('1.3.0 is installed.') && !back());
		f.contentWindow.location.reload();
		await wait(50);
		await until('it is still there after a reload', () => over() === failed && told().length === 5 && goOn());
		check('which is no news to a screen reader', !$('#said').textContent);

		await fetch('/test/window');
		update().click();
		await until('the new version', () => back() === 'Updated to 1.3.0.' && line() === 'Version 1.3.0');
		await until('each row', () => rows() === 'App1.3.0 · Current|Windows window1.3.0 · Current|SkillsCurrent');
		check('nothing is left', !update() && !goOn());`, func() http.Handler {
		c := newComputer(t)
		qbs := install(t, version)
		qbs.window(t).put("an earlier window")
		s := newSynced(t, c.Path("."))
		s.sync("")
		release := publishNewest(t)
		h := page(t, qbs.bin, c.Path("repos"))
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
	if os.Geteuid() == 0 {
		t.Skip("no folder is closed to this user")
	}
	wrong := browser.Play(t, pressing+`
		const windows = `+strconv.FormatBool(runtime.GOOS == "windows")+`; // which has no sudo
		await until('the version', () => line() === 'Update unfinished');
		$('#version').click();
		await until('the command of the row', () => rows().includes('Older than qbsqbs ' + (windows ? 'sync' : 'update') + 'Copy'));
		check('no button', !update());
		await click();
		if (windows) {
			await until('what to do', () => $('.new')?.nextElementSibling?.textContent === 'To update, download the new version there.');
			check('neither a button nor a command: ' + box().textContent, !update() && !copies());
			return;
		}
		await until('the command for qbs', () => $('#copy-update')?.dataset.copy === 'sudo qbs update');
		check('no button now', !update() && box().textContent.includes('qbs may not replace itself in its folder. Run this in a terminal.'));`, func() http.Handler {
		c := newComputer(t)
		s := newSynced(t, c.Path("."))
		s.sync("")
		s.earlier("wizard")
		publishNewest(t)
		qbs := install(t, version)
		machine.CloseFolder(t, filepath.Dir(qbs.path))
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
		await until('what to do', () => $('.new').nextElementSibling?.textContent === 'To update, download the new version there.');
		check('neither a button nor a command: ' + box().textContent, !update() && !copies());`, func() http.Handler {
		c := newComputer(t)
		h := page(t, program, c.Path("repos"))
		// What qbs answers on Windows from a folder that is not the user's.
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
		if !machine.Until(func() bool {
			_, said, _ = serving.Get(b, "/api/update")
			return !strings.Contains(said, `"ended":null`)
		}) {
			t.Fatalf("it does not end: %s", said)
		}
		return said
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
	qbs := install(t, version)
	own := qbs.window(t)
	own.put("an earlier window")
	s := newSynced(t, c.Path("."))
	s.sync("")
	release := publishNewest(t)
	_, window := holdWindow(release, newest)
	sent := watch(release, windowFile)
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
	if !machine.Until(func() bool { return sent.count(windowFile) > 0 }) {
		t.Fatal("the update never came to the window")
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

// midUpdate is a qbs that has replaced itself, and is held back at its window until next.
type midUpdate struct {
	serving *app
	browser *http.Client
	folder  string
	next    func()
}

func (m midUpdate) post(path, body string) (status int, said string) {
	m.serving.T.Helper()
	res, err := m.browser.Post("http://qbs.localhost:"+m.serving.port()+path, "application/json", strings.NewReader(body))
	if err != nil {
		m.serving.T.Error(err)
		return 0, ""
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(text)
}

// untilSays waits until the page is told want of the update.
func (m midUpdate) untilSays(want string) {
	m.serving.T.Helper()
	said := ""
	if !machine.Until(func() bool {
		_, said, _ = m.serving.Get(m.browser, "/api/update")
		return strings.Contains(said, want)
	}) {
		m.serving.T.Fatalf("it never says %s: %s", want, said)
	}
}

func newMidUpdate(t *testing.T, serve func(*computer) http.Handler) midUpdate {
	t.Helper()
	c := newComputer(t)
	qbs := install(t, version)
	qbs.window(t).put("an earlier window")
	newSynced(t, c.Path(".")).sync("")
	if serve != nil {
		usual.serve(t, serve(c))
	}
	release := publishNewest(t)
	holdWindow(release, newest)
	sent := watch(release, windowFile)
	serving := startServing(t, qbs.bin, c.Path("repos"))
	m := midUpdate{serving, serving.Browser(), c.Path("repos"), func() { sent.next <- struct{}{} }}
	serving.Get(m.browser, serving.Opened)
	m.post("/api/update-check", "{}")
	m.post("/api/update", `{"version":"1.3.0"}`)
	m.untilSays("updating the Windows window")
	qbs.is(newest)
	return m
}

// The icon asks for the address in this way, and the qbs that it starts is the new one already.
func TestAClickOnTheIconDuringAnUpdateStartsNoOther(t *testing.T) {
	m := newMidUpdate(t, nil)
	click := func() addressLine {
		t.Helper()
		cmd := exec.Command(m.serving.cmd.Path, "app", "--address", m.folder)
		cmd.Env = environment()
		said, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return fitsContract(t, string(said))
	}
	_, app, _ := m.serving.Get(m.browser, "/api/versions")
	if !strings.Contains(app, `"version":"1.2.3"`) {
		t.Fatalf("not the old one: %s", app)
	}
	line := click()
	b := m.serving.Browser()
	if status, _, at := m.serving.Get(b, line.Address); status != http.StatusOK || !strings.HasPrefix(at, "http://qbs.localhost:"+m.serving.port()+"/") {
		t.Errorf("the click leads to %s, %d", at, status)
	}
	if _, said, _ := m.serving.Get(b, "/api/update"); !strings.Contains(said, `"busy":true`) {
		t.Errorf("the click does not show the update: %s", said)
	}

	m.next()
	m.untilSays(`"restart":"1.3.0"`)
	if late := click(); late.Started != line.Started {
		t.Errorf("a click just after the update leads to %+v, before to %+v", late, line)
	}
	m.post("/api/restart", "{}")
	if again := click(); again.Started == line.Started || !strings.Contains(again.Address, ":"+m.serving.port()+"/") {
		t.Errorf("after the update the icon leads to %+v, before to %+v", again, line)
	}
}

func TestTheNewQbsHasThePortFromTheOldAndLetsInAnew(t *testing.T) {
	m := newMidUpdate(t, nil)
	m.next()
	m.untilSays(`"restart":"1.3.0"`)

	// Another program wants the port, at each of its addresses, as fast as it can.
	taking, stop, taken := sync.WaitGroup{}, make(chan struct{}), make(chan string, 2)
	for network, host := range map[string]string{"tcp4": "127.0.0.1", "tcp6": "::1"} {
		if network == "tcp6" {
			if probe, err := net.Listen("tcp6", "[::1]:0"); err != nil {
				continue // this computer has none
			} else {
				probe.Close()
			}
		}
		taking.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if got, err := net.Listen(network, net.JoinHostPort(host, m.serving.port())); err == nil {
					got.Close()
					taken <- host
					return
				}
			}
		})
	}
	old := m.browser
	status, said := m.post("/api/restart", "{}")
	var answer struct{ Ticket string }
	if err := json.Unmarshal([]byte(said), &answer); err != nil || status != http.StatusOK || answer.Ticket == "" {
		t.Fatalf("%d %s, %v", status, said, err)
	}
	machine.Until(func() bool {
		status, said, _ = m.serving.Get(old, "/api/update")
		return status == http.StatusForbidden
	})
	close(stop)
	taking.Wait()
	select {
	case host := <-taken:
		t.Errorf("another program got the port at %s", host)
	default:
	}
	if status != http.StatusForbidden {
		t.Fatalf("the pass of the old qbs still counts: %d %s", status, said)
	}

	if status, _, at := m.serving.Get(old, "/?page=setup&ticket="+answer.Ticket); status != http.StatusOK || !strings.HasSuffix(at, "/?page=setup") {
		t.Errorf("the ticket leads to %s, %d", at, status)
	}
	if status, _, _ := m.serving.Get(m.serving.Browser(), "/?ticket="+answer.Ticket); status != http.StatusForbidden {
		t.Errorf("the ticket works again: %d", status)
	}
	if _, said, _ := m.serving.Get(old, "/api/versions"); !strings.Contains(said, `"version":"1.3.0"`) || !strings.Contains(said, `"inTerminal":true`) {
		t.Errorf("not the new one, in the same terminal: %s", said)
	}
	if status, said := m.post("/api/restart", "{}"); status != http.StatusConflict {
		t.Errorf("without an update it starts anew: %d %s", status, said)
	}
}

// A browser connects before it asks, and the old qbs may have been told to make way in between.
func TestTheOldQbsAnswersWhoeverConnectedBeforeItMadeWay(t *testing.T) {
	m := newMidUpdate(t, nil)
	m.next()
	m.untilSays(`"restart":"1.3.0"`)
	var early [2]net.Conn // the second never asks anything, like a spare one of a browser
	for i := range early {
		conn, err := net.Dial("tcp", m.serving.Address)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		early[i] = conn
	}
	m.post("/api/restart", "{}")       // it connects later, so qbs has taken the early ones by now
	time.Sleep(200 * time.Millisecond) // it is making way by now
	b := &http.Client{Jar: m.browser.Jar, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(context.Context, string, string) (net.Conn, error) {
		return early[0], nil
	}}}
	if status, said, _ := m.serving.Get(b, "/api/update"); status != http.StatusOK || !strings.Contains(said, `"restart":"1.3.0"`) {
		t.Errorf("the old one answers %d %s", status, said)
	}
	m.browser.Timeout = machine.Patience
	status := 0
	if !machine.Until(func() bool {
		status, _, _ = m.serving.Get(m.browser, "/api/update")
		return status == http.StatusForbidden
	}) {
		t.Errorf("the new one does not take over: %d", status)
	}
}

// A newer qbs may tell it to stop just as it makes way.
func TestTheOldQbsStopsWhenToldToWhileItMakesWay(t *testing.T) {
	m := newMidUpdate(t, nil)
	m.next()
	m.untilSays(`"restart":"1.3.0"`)
	early, err := net.Dial("tcp", m.serving.Address)
	if err != nil {
		t.Fatal(err)
	}
	defer early.Close()
	m.post("/api/restart", "{}")
	time.Sleep(200 * time.Millisecond) // it is making way by now
	key, err := m.serving.key()
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, "http://qbs.localhost:"+m.serving.port()+"/api/stop", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "qbs once."+key.Asks("POST /api/stop", m.serving.port(), "once"))
	b := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(context.Context, string, string) (net.Conn, error) {
		return early, nil
	}}}
	res, err := b.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("it does not take the stop: %d", res.StatusCode)
	}
	m.serving.ends(t)
}

func TestWhatQbsWasAskedIsFinishedBeforeItStartsAnew(t *testing.T) {
	asked, goOn := make(chan struct{}), make(chan struct{})
	m := newMidUpdate(t, func(c *computer) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method+" "+r.URL.Path == "POST /api/v1/user/repos" {
				close(asked)
				<-goOn
			}
			c.ServeHTTP(w, r)
		})
	})
	made, ticket := make(chan string, 1), make(chan string, 1)
	go func() { // it waits for the update, then runs
		_, said := m.post("/api/projects", recipeBox)
		made <- said
	}()
	time.Sleep(200 * time.Millisecond)
	m.next()
	<-asked
	m.untilSays(`"restart":"1.3.0"`)
	go func() {
		_, said := m.post("/api/restart", "{}")
		ticket <- said
	}()
	time.Sleep(500 * time.Millisecond)
	select {
	case said := <-ticket:
		t.Errorf("it did not wait for the project: %s", said)
	default:
	}
	if status, _, _ := m.serving.Get(m.browser, "/api/overview"); status != http.StatusOK {
		t.Errorf("it does not answer meanwhile: %d", status)
	}
	m.post("/api/update", `{"version":""}`) // from another tab
	if _, said, _ := m.serving.Get(m.browser, "/api/update"); !strings.Contains(said, `"busy":false`) {
		t.Errorf("another update holds up the restart: %s", said)
	}
	close(goOn)
	if said := <-made; !strings.Contains(said, `{"project":"recipe-box"}`) {
		t.Errorf("the project is not whole: %s", said)
	}
	if said := <-ticket; !strings.Contains(said, `"ticket":"`) {
		t.Errorf("no ticket after it: %s", said)
	}
}

// Two tabs of one browser show the page. One of them started the update.
func TestAnotherTabThatFollowsTheUpdateComesBackToo(t *testing.T) {
	var sent *sending
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() === 'Version 1.2.3');
		$('#version').click();
		await until('the check', button);
		await click(); await offer();
		update().click();
		await until('qbs is named', () => doing() === 'Updating qbs to 1.3.0…');
		const tab = Object.assign(document.createElement('iframe'), { src:'/?page=setup', width:1280, height:900 });
		document.body.append(tab);
		const other = id => tab.contentDocument.getElementById(id);
		await until('the other tab follows', () => other('doing').textContent === doing());
		await fetch('/test/next');
		await until('this one comes back', () => back() === 'Updated to 1.3.0.' && line() === 'Version 1.3.0');
		await until('and the other', () => other('version').textContent === 'Version 1.3.0' && !other('doing') && other('versions'));
		await wait(3000);
		check('both stay: ' + other('updated')?.textContent, !other('updated') && !over() && other('version').textContent === 'Version 1.3.0');`, func() http.Handler {
		c := newComputer(t)
		sent = watch(publishNewest(t), qbsFile)
		return does(page(t, install(t, version).bin, c.Path("repos")), "/test/next", func() { sent.next <- struct{}{} })
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestGoingOnAfterAFailedPart(t *testing.T) {
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() === 'Version 1.2.3');
		$('#version').click();
		await until('the check', button);
		await click(); await offer();
		update().click();
		await until('the end', () => over() && goOn());
		check('it says why: ' + told()[1], told()[1].startsWith('could not update the Windows window: '));
		await until('the rows say so too', () => rows().startsWith('App1.3.0 is installed. Press "Go on to 1.3.0" to start it.|Windows windowOlder than qbs'));
		same('what is left', after(), 'Updates the Windows window.' + then);
		await fetch('/test/another');
		comeBack();
		await until('the button is not named for another version', () => rows().startsWith('App1.2.9 is installed. Stop qbs in its terminal and start it again to finish updating.|'));
		await fetch('/test/back');
		comeBack();
		await until('and is again', () => rows().startsWith('App1.3.0 is installed. Press "Go on to 1.3.0"'));
		check('any page can still say to click the icon: ' + line(), line().startsWith('1.3.0 is installed. Stop qbs in its terminal'));
		goOn().focus();
		goOn().click();
		check('the focus stays on what runs', doing() === 'Restarting qbs…' && f.contentDocument.activeElement === update());
		await until('the new version', () => rows().startsWith('App1.3.0 · Current|Windows windowOlder than qbs') && update() && after());
		check('not everything is updated: ' + line(), line() === 'Update unfinished' && !back() && update() && after() === 'Updates the Windows window.');`, func() http.Handler {
		c := newComputer(t)
		qbs := install(t, version)
		own := qbs.window(t)
		own.put("the window of " + version)
		own.note(version) // as old as the qbs that runs, and older than the one that waits
		publishNewest(t)  // without a window
		h := page(t, qbs.bin, c.Path("repos"))
		updated := filepath.Join(t.TempDir(), machine.Exe("qbs"))
		h = does(h, "/test/another", func() {
			if err := os.Rename(qbs.path, updated); err != nil {
				t.Error(err)
			}
			qbs.update("1.2.9")
		})
		return does(h, "/test/back", func() { qbs.replace(updated) })
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

// The new qbs says its version and finishes the update, but ends as soon as it takes over.
func TestWhenTheNewQbsEndsAtOnceTheIconFinishes(t *testing.T) {
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() === 'Version 1.2.3');
		$('#version').click();
		await until('the check', button);
		await click(); await offer();
		update().click();
		await until('it starts anew', () => doing() === 'Restarting qbs…');
		await wait(25000);
		check('it still waits', doing() === 'Restarting qbs…' && !over());
		await wait(6000);
		await until('the end', () => over() && !doing());
		same('it says what to do', [over(), $('#said').textContent.split('\n')[0]], Array(2).fill('Almost done. Click the qbs icon to finish.'));
		check('the page is whole', button() && !goOn() && !back() && !update());
		await fetch('/test/click');
		f.contentWindow.location.reload();
		await wait(50);
		await until('the click works', () => line() === 'Version 1.3.0');`, func() http.Handler {
		c := newComputer(t)
		program, err := newestProgram()
		if err != nil {
			t.Fatal(err)
		}
		real := filepath.Join(t.TempDir(), machine.Exe("qbs"))
		if err := os.WriteFile(real, program, 0o755); err != nil {
			t.Fatal(err)
		}
		publish(t, newest, machine.Carrying(t, "#!/bin/sh\n[ -z \"$QBS_RESTARTED\" ] || exit 1\nexec '"+real+"' \"$@\"\n"))
		h, click := fromIcon(t, install(t, version), c.Path("repos"))
		return does(h, "/test/click", click)
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

// The new qbs cannot be started any more once the old one is done with a project.
func TestWhenTheNewQbsCannotBeStartedTheOldGoesOn(t *testing.T) {
	const almost = "Almost done. Click the qbs icon to finish."
	wrong := browser.Play(t, pressing+`
		await until('the version', () => line() === 'Version 1.2.3');
		$('#version').click();
		await until('the check', button);
		await click(); await offer();
		update().click();
		await until('qbs is named', () => doing() === 'Updating qbs to 1.3.0…');
		await fetch('/test/project');
		await until('it waits', () => doing() === 'Restarting qbs…');
		await fetch('/test/break');
		await until('the end', () => over() && !doing());
		same('it says what to do', over(), '`+almost+`');
		check('no button leads nowhere', !goOn() && !back() && !update());
		comeBack();
		await wait(300);
		await until('the old one goes on', () => rows().startsWith('App1.2.3') || rows().startsWith('App1.3.0 is installed.'));
		await fetch('/test/click');
		f.contentWindow.location.reload();
		await wait(50);
		await until('the click works', () => line() === 'Version 1.3.0');`, func() http.Handler {
		c := newComputer(t)
		asked, goOn := make(chan struct{}), make(chan struct{})
		usual.serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method+" "+r.URL.Path == "POST /api/v1/user/repos" {
				close(asked)
				<-goOn
			}
			c.ServeHTTP(w, r)
		}))
		sent := watch(publishNewest(t), qbsFile)
		qbs := install(t, version)
		away := filepath.Join(t.TempDir(), "away")
		starts := func(can bool) {
			mode, from, to := os.FileMode(0o600), qbs.path, away
			if can {
				mode, from, to = 0o755, away, qbs.path
			}
			var err error
			if runtime.GOOS == "windows" { // which has no such modes, and takes one that is gone for a virus
				if err = os.Rename(from, to); err == nil && !can {
					err = os.WriteFile(qbs.path, []byte("no program"), 0o600)
				}
			} else {
				err = os.Chmod(qbs.path, mode)
			}
			if err != nil {
				t.Error(err)
			}
		}
		way, click := fromIcon(t, qbs, c.Path("repos"))
		h := does(way, "/test/project", func() {
			go machine.Request(way, "POST", "http://localhost/api/projects", recipeBox)
			time.Sleep(200 * time.Millisecond) // it waits for the update by now
			sent.next <- struct{}{}
			<-asked
		})
		h = does(h, "/test/break", func() { starts(false); close(goOn) })
		return does(h, "/test/click", func() { starts(true); click() })
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

// It is started here as contracts/restart.md says, without a folder, so that it first asks git.
func TestOneThatTakesAnothersPlaceKeepsThePortToItself(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Windows has no /proc, which shows what a program has open")
	}
	c := newComputer(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	started := machine.Program(t, bin, "git", "QBS_RESTARTED", "readlink /proc/$$/fd/* >>'"+filepath.Join(bin, "open")+"'\nexec '"+git+"' \"$@\"")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	port, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	file, err := port.(*net.TCPListener).File()
	if err != nil {
		t.Fatal(err)
	}
	path, err := program()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, "app")
	var said strings.Builder
	cmd.Dir, cmd.Stdout, cmd.Stderr = c.Path("repos"), &said, &said
	cmd.Env, cmd.ExtraFiles = append(environment(), "QBS_RESTARTED=3"), []*os.File{file}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	_ = port.Close()
	a := &app{T: t, Address: port.Addr().String(), cmd: cmd, home: os.Getenv("HOME")}
	if running, ok := (overviewfiles.Instances{Key: a.key}).Find(a.port()); !ok || running.Folder == "" {
		t.Errorf("it does not serve at the port it was handed: %+v", running)
	}
	a.stop(t)
	if said.Len() != 0 {
		t.Errorf("it said %q", said.String())
	}
	if text, err := os.ReadFile(started); err != nil || !strings.Contains(string(text), "QBS_RESTARTED=\n") {
		t.Errorf("git was started with %q, %v", text, err)
	}
	if text, err := os.ReadFile(filepath.Join(bin, "open")); err != nil || strings.Contains(string(text), "socket:") {
		t.Errorf("git has the port too: %s, %v", text, err)
	}
}
