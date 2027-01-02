package qbs_test

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// installed is a qbs of the test's own, which it can replace while it runs.
type installed struct {
	t    *testing.T
	path string
}

// install puts release version in a folder of its own.
func install(t *testing.T, version string) installed {
	t.Helper()
	i := installed{t, filepath.Join(t.TempDir(), machine.Exe("qbs"))}
	i.update(version)
	return i
}

func (i installed) bin() (string, error) { return i.path, nil }

// update puts release version in place of the qbs that is there, as qbs update does.
func (i installed) update(version string) {
	i.t.Helper()
	next, err := releaseOf(version)
	if err == nil {
		err = os.WriteFile(i.path+".next", next, 0o755)
	}
	if err != nil {
		i.t.Fatal(err)
	}
	i.replace(i.path + ".next")
}

var releases sync.Map

// releaseOf returns the qbs of version, built once for this run.
func releaseOf(version string) ([]byte, error) {
	once, _ := releases.LoadOrStore(version, sync.OnceValues(func() ([]byte, error) {
		built, err := build(version, usual.url, taken, nil)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(built)
	}))
	return once.(func() ([]byte, error))()
}

func (i installed) replace(with string) {
	i.t.Helper()
	now := time.Now()
	if err := os.Chtimes(with, now, now); err != nil {
		i.t.Fatal(err)
	}
	// Windows lets a program that runs be renamed, but not replaced.
	if runtime.GOOS == "windows" {
		if err := os.Rename(i.path, fmt.Sprintf("%s.%d.old", i.path, now.UnixNano())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			i.t.Fatal(err)
		}
	}
	if err := os.Rename(with, i.path); err != nil {
		i.t.Fatal(err)
	}
}

// offline sends what qbs asks of the internet to a program that wants no request.
func offline(t *testing.T) {
	t.Helper()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("it asked the internet: %s %s", r.Method, r.URL)
		http.Error(w, "no", http.StatusBadGateway)
	}))
	t.Cleanup(proxy.Close)
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(name, proxy.URL)
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
}

// does lets a script of the page have the test do something, at an address of its own.
func does(page http.Handler, path string, do func()) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == path {
			do()
			return
		}
		page.ServeHTTP(w, r)
	})
}

// comeBack is what the page sees when the user comes back to it.
const comeBack = `const comeBack = () => f.contentWindow.dispatchEvent(new Event('focus'));
	const line = () => $('#version').textContent, row = () => $('#versions').closest('section').querySelector('.con');
`

// fromIcon is the page of qbs as a click on its icon opens it. Each click opens it anew. On
// Windows the icon starts qbs's own window, which asks qbs for an address.
func fromIcon(t *testing.T, qbs installed, folder string) (h http.Handler, click func()) {
	t.Helper()
	var page atomic.Pointer[http.Handler]
	opens := func(address string) {
		at, err := url.Parse(address)
		if err != nil {
			t.Error(err)
			return
		}
		a := &app{T: t, Address: net.JoinHostPort("127.0.0.1", at.Port()), Opened: address}
		h, err := a.letIn()
		if err != nil {
			t.Error(err)
			return
		}
		page.Store(&h)
	}
	if runtime.GOOS == "windows" {
		click = func() {
			cmd := exec.Command(qbs.path, "app", "--address", folder)
			cmd.Env, cmd.WaitDelay = environment(), time.Second
			out, err := cmd.StdoutPipe()
			if err == nil {
				err = cmd.Start()
			}
			if err != nil {
				t.Error(err)
				return
			}
			t.Cleanup(func() { killAll(cmd); _ = cmd.Wait() })
			line, err := bufio.NewReader(out).ReadString('\n')
			if err != nil {
				t.Errorf("qbs said %q, %v", line, err)
				return
			}
			opens(fitsContract(t, line).Address)
		}
	} else {
		standInWSL(t, "nat")
		t.Setenv("WSL_DISTRO_NAME", "")
		opened := machine.Program(t, t.TempDir(), "google-chrome", "", "")
		t.Setenv("PATH", filepath.Dir(opened)+string(os.PathListSeparator)+os.Getenv("PATH"))
		clicks := 0
		click = func() {
			clicks++
			_, kill := inBackground(t, qbs.bin, "app", "--from-icon", folder)
			t.Cleanup(kill)
			lines := strings.Fields(machine.Eventually(t, opened, clicks))
			opens(strings.TrimPrefix(lines[len(lines)-1], "--app="))
		}
	}
	click()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*page.Load()).ServeHTTP(w, r) }), click
}

func TestVersionLineLeadsThroughAnUpdate(t *testing.T) {
	wrong := browser.Play(t, comeBack+`
		await until('the version', () => line() === 'Version 1.2.3');
		check('it is just above Setup', $('#version').nextElementSibling === $('[data-to=setup]'));
		check('the keyboard reaches it', $('#version').tagName === 'BUTTON' && $('#version').tabIndex === 0 && !$('#version').hidden);
		$('#version').click();
		await until('its part of Setup', () => f.contentDocument.activeElement === $('#versions') && $('#code-server'));
		const at = $('#versions').getBoundingClientRect();
		check('it is in view', at.top >= 0 && at.bottom <= f.contentWindow.innerHeight);
		check('current: ' + row().textContent, row().textContent === 'App1.2.3 · Current' && row().querySelector('[aria-label=Ready] svg'));
		check('outside WSL there is no row for a Windows window', !$('#versions').closest('section').textContent.includes('Windows window'));

		await fetch('/test/break');
		comeBack();
		await wait(500);
		check('a file that does not start is no update: ' + line(), line() === 'Version 1.2.3');

		await fetch('/test/update');
		comeBack();
		const waits = '1.3.0 is installed. Click the qbs icon to finish updating.';
		await until('the new one', () => line() === waits);
		check('waits: ' + row().textContent, row().textContent === 'App' + waits && row().querySelector('[aria-label="Needs attention"] .tri'));

		f.style.width = '420px';
		const narrow = $('#version').getBoundingClientRect();
		check('a narrow window shows all of it', narrow.left >= 0 && narrow.right <= f.contentWindow.innerWidth && f.contentDocument.elementFromPoint(narrow.x + narrow.width / 2, narrow.y + narrow.height / 2) === $('#version'));
		f.style.width = '';

		await fetch('/test/click');
		f.contentWindow.location.reload();
		await wait(50);
		await until('the new version', () => line() === 'Version 1.3.0' && row().textContent === 'App1.3.0 · Current');`, func() http.Handler {
		c := newComputer(t)
		offline(t)
		qbs := install(t, "1.2.3")
		h, click := fromIcon(t, qbs, c.Path("repos"))
		h = does(h, "/test/click", click)
		h = does(h, "/test/update", func() { qbs.update("1.3.0") })
		return does(h, "/test/break", func() {
			broken := filepath.Join(t.TempDir(), machine.Exe("qbs"))
			if err := os.WriteFile(broken, []byte("not a program"), 0o755); err != nil {
				t.Error(err)
			}
			qbs.replace(broken)
		})
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

// Setup's parts arrive one by one. One that arrives above the part the user went to leaves what
// they see where it is: that part, or what they went on to read above it.
func TestVersionPartStaysPutWhenMoreArrivesAboveIt(t *testing.T) {
	for name, user := range map[string]struct{ then, sees string }{
		"the part is in view": {``, `Math.abs(top() - was) < 2`},
		"the user reads above it": {
			then: `f.height = 300;
				$('#scroll').scrollTop = 0;
				check('the part is out of view', top() > $('#scroll').getBoundingClientRect().bottom);`,
			sees: `$('#scroll').scrollTop === 0`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			wrong := browser.Play(t, comeBack+`
				await until('the version', () => line().startsWith('Version'));
				const real = f.contentWindow.fetch;
				let arrive;
				const held = new Promise(go => { arrive = go; });
				f.contentWindow.fetch = async (to, how) => {
					if (to === '/api/sandboxes') await held;
					return real.call(f.contentWindow, to, how);
				};
				$('#version').click();
				await until('its part of Setup', () => f.contentDocument.activeElement === $('#versions') && $('#code-server'));
				const top = () => Math.round($('#versions').getBoundingClientRect().top);
				`+user.then+`
				const was = top();
				arrive();
				await until('the sandboxes above it', () => [...f.contentDocument.querySelectorAll('#setup h2')].some(h => h.textContent === 'Sandboxes'));
				check('it was at ' + was + ' and is at ' + top() + ', scrolled ' + $('#scroll').scrollTop, `+user.sees+`);`, func() http.Handler {
				return newComputer(t).Page
			})
			if wrong != "" {
				t.Error("wrong:", wrong)
			}
		})
	}
}

func TestVersionLineOfOneBuiltFromSourceInATerminal(t *testing.T) {
	const source = "1.2.4-0.20261229120000-abcdef123456"
	wrong := browser.Play(t, comeBack+`
		await until('the version', () => line() === 'Version `+source+`');
		$('#version').click();
		await until('its part of Setup', () => row());
		check('source: ' + row().textContent, row().textContent === 'AppBuilt from source' && row().querySelector('[aria-label="Not from a release"] .ring'));
		await fetch('/test/update');
		comeBack();
		const waits = '1.3.0 is installed. Stop qbs in its terminal and start it again to finish updating.';
		await until('the new one', () => line() === waits && row().textContent === 'App' + waits);`, func() http.Handler {
		c := newComputer(t)
		offline(t)
		qbs := install(t, source)
		if said, err := exec.Command(qbs.path, "--version").Output(); err != nil || string(said) != "qbs "+source+"\n" {
			t.Errorf("qbs --version says %q, %v", said, err)
		}
		return does(page(t, qbs.bin, c.Path("repos")), "/test/update", func() { qbs.update("1.3.0") })
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}
