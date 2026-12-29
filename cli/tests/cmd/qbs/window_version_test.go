package qbs_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// windowRow finds the Windows window's row, which is not there until qbs has said.
const windowRow = comeBack + `const win = () => [...($('#versions')?.closest('section').querySelectorAll('.con') ?? [])].find(c => c.querySelector('b').textContent === 'Windows window');
	const says = () => win()?.querySelector('small').textContent, marked = label => win().querySelector('[aria-label="' + label + '"]');
`

// ownWindow is qbs's own window in the stand-in for Windows, and the note beside it.
type ownWindow struct {
	t            *testing.T
	exe, version string
}

func (w windows) ownWindow(t *testing.T) ownWindow {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(w.folder, "qbs"), 0o755); err != nil {
		t.Fatal(err)
	}
	return ownWindow{t, filepath.Join(w.folder, "qbs", "qbs-window.exe"), filepath.Join(w.folder, "qbs", "qbs-window.version")}
}

// put puts program in place, as a qbs does that keeps no track of it.
func (w ownWindow) put(program string) {
	w.t.Helper()
	if err := os.WriteFile(w.exe, []byte(program), 0o755); err != nil {
		w.t.Error(err)
	}
}

// note writes down that the window in place came from release.
func (w ownWindow) note(release string) {
	w.t.Helper()
	program, err := os.ReadFile(w.exe)
	if err == nil {
		err = os.WriteFile(w.version, fmt.Appendf(nil, "%s %x\n", release, sha256.Sum256(program)), 0o644)
	}
	if err != nil {
		w.t.Error(err)
	}
}

func TestTheWindowsWindowRowFollowsWhatIsInstalled(t *testing.T) {
	const current = "Windows window" + version + " · Current"
	wrong := browser.Play(t, windowRow+`
		await until('the row', () => says() === 'Not installed');
		check('not installed has no triangle', marked('Not installed').querySelector('.ring') && !win().querySelector('.tri') && !win().querySelector('button'));
		check('and no complaint: ' + line(), line() === 'Version `+version+`');

		const older = async (why, path) => {
			await fetch(path);
			comeBack();
			await until(why, () => says() === 'Older than qbs' && line() === 'Update unfinished');
			check(why + ' has a triangle', marked('Needs attention').querySelector('.tri'));
		};
		await older('one from before qbs kept track', '/test/old');
		const bad = $('#version .bad');
		check('the line has a triangle, in the colour of text', bad && f.contentWindow.getComputedStyle(bad, '::before').borderBottomStyle === 'solid' && f.contentWindow.getComputedStyle(bad).color === f.contentWindow.getComputedStyle(f.contentDocument.body).color);
		const command = win().querySelector('code').textContent;
		check('the command: ' + command, command === 'qbs update' && win().querySelector('button').dataset.copy === command);
		$('#version').click();
		await until('its part of Setup', () => f.contentDocument.activeElement === $('#versions'));

		await fetch('/test/run?' + new URLSearchParams({ command }));
		comeBack();
		await until('current', () => win().textContent === '`+current+`' && line() === 'Version `+version+`');
		check('ready', marked('Ready').querySelector('svg'));

		await fetch('/test/wrong');
		comeBack();
		await wait(500);
		check('a failed install leaves it right: ' + says(), win().textContent === '`+current+`');

		await older('one that another put over it', '/test/replace');
		await older('one with a note of an older release', '/test/older');
		await fetch('/test/newer');
		comeBack();
		await until('a newer one is fine', () => says() === '99.0.0 · Current' && line() === 'Version `+version+`');

		await older('older again', '/test/older');
		await fetch('/test/update');
		comeBack();
		await until('the installed qbs comes first', () => line() === '99.1.0 is installed. Stop qbs in its terminal and start it again to finish updating.');
		check('and the window still says: ' + says(), says() === 'Older than qbs');`, func() http.Handler {
		c := newComputer(t)
		standInWSL(t, "nat")
		w := standInWindows(t)
		own := w.ownWindow(t)
		name := "qbs-window_" + version + "_windows_" + runtime.GOARCH + ".exe"
		release := machine.Releases(t, version, map[string]string{name: "#!/bin/sh\n"})
		release.Files["SHA256SUMS"] = sums(release.Files)
		folder := c.Path("my repos")
		if err := os.MkdirAll(filepath.Join(folder, "one", ".specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		qbs := install(t, version)

		h := page(t, qbs.bin, folder)
		h = does(h, "/test/old", func() { own.put("an earlier window") })
		h = does(h, "/test/replace", func() { own.put("another window") })
		h = does(h, "/test/older", func() { own.note("0.0.1") })
		h = does(h, "/test/newer", func() { own.note("99.0.0") })
		h = does(h, "/test/update", func() { qbs.update("99.1.0") })
		h = does(h, "/test/wrong", func() {
			release.Files[name] = "#!/bin/sh\nchanged"
			if err := runQbs(folder, []string{"app", "--icon", folder}, nil, &strings.Builder{}, &strings.Builder{}); err == nil {
				t.Error("it installed a window with a wrong checksum")
			}
		})
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/test/run" {
				h.ServeHTTP(rw, r)
				return
			}
			// As pasted into a shell that finds this qbs.
			shell := exec.Command("sh", "-c", r.URL.Query().Get("command"))
			shell.Env = append(environment(), "PATH="+filepath.Dir(qbs.path)+string(os.PathListSeparator)+os.Getenv("PATH"))
			if said, err := shell.CombinedOutput(); err != nil {
				t.Errorf("the command: %v: %s", err, said)
			}
		})
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestAQbsBuiltFromSourceComparesNoWindow(t *testing.T) {
	const source = "1.2.4-0.20261229120000-abcdef123456"
	wrong := browser.Play(t, windowRow+`
		await until('the row', () => says() === 'Built from source');
		check('no triangle, and no complaint: ' + line(), marked('Not from a release').querySelector('.ring') && line() === 'Version `+source+`');`, func() http.Handler {
		c := newComputer(t)
		standInWSL(t, "nat")
		standInWindows(t).ownWindow(t).put("a window")
		return page(t, install(t, source).bin, c.Path("repos"))
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

// No folder is in the row's command, so it updates the window also of an app on a folder
// that no icon can open.
func TestTheWindowOfAnAppOnAnyFolderIsUpdatedByTheRowsCommand(t *testing.T) {
	c := newComputer(t)
	standInWSL(t, "nat")
	own := standInWindows(t).ownWindow(t)
	own.put("an earlier window")
	name := "qbs-window_" + version + "_windows_" + runtime.GOARCH + ".exe"
	release := machine.Releases(t, version, map[string]string{name: "this release's"})
	release.Files["SHA256SUMS"] = sums(release.Files)
	folder := c.Path("it's $HOME repos (work)")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	qbs := install(t, version)
	serving, _, err := startQbs(qbs.bin, folder, 1, "app", folder)
	if err != nil {
		t.Fatal(err)
	}
	serving.T = t
	defer serving.stop(t)
	b := serving.Browser()
	serving.Get(b, serving.Opened)
	row := func() (command, window string) {
		t.Helper()
		_, said, _ := serving.Get(b, "/api/versions")
		var versions struct {
			Window struct{ Command, Version string }
		}
		if err := json.Unmarshal([]byte(said), &versions); err != nil {
			t.Fatal(err, said)
		}
		return versions.Window.Command, versions.Window.Version
	}

	command, _ := row()
	// As pasted into a shell that finds this qbs.
	shell := exec.Command("sh", "-c", command)
	shell.Env = append(environment(), "PATH="+filepath.Dir(qbs.path)+string(os.PathListSeparator)+os.Getenv("PATH"))
	if said, err := shell.CombinedOutput(); err != nil {
		t.Fatalf("the command %q: %v: %s", command, err, said)
	}
	if program, err := os.ReadFile(own.exe); err != nil || string(program) != "this release's" {
		t.Errorf("after %q the window is %q, %v", command, program, err)
	}
	if command, window := row(); command != "" || window != version {
		t.Errorf("the row still says %q for %q", command, window)
	}
}
