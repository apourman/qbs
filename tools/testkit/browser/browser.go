// Package browser plays a person using one of qbs's pages, for tests.
package browser

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// Find returns chrome-headless-shell: $QBS_TEST_CHROME, then PATH, then a Playwright
// download. Without one it skips the test, or fails it where $QBS_TEST_NEEDS_CHROME is set.
func Find(t *testing.T) string {
	t.Helper()
	if path := os.Getenv("QBS_TEST_CHROME"); path != "" {
		return path
	}
	if path, err := exec.LookPath("chrome-headless-shell"); err == nil {
		return path
	}
	home, _ := os.UserHomeDir()
	if found, _ := filepath.Glob(filepath.Join(home, ".cache/ms-playwright/chromium_headless_shell-*/*/chrome-headless-shell")); len(found) > 0 {
		return found[len(found)-1]
	}
	const none = "no chrome-headless-shell found; set QBS_TEST_CHROME"
	if os.Getenv("QBS_TEST_NEEDS_CHROME") != "" {
		t.Fatal(none)
	}
	t.Skip(none)
	return ""
}

// stage shows the page in a frame of the same origin, so a script can use it.
const stage = `<!doctype html><body><iframe src="/" width="1280" height="900"></iframe><script>
const f = document.querySelector('iframe'), wait = ms => new Promise(r => setTimeout(r, ms));
const $ = s => f.contentDocument.querySelector(s), $$ = s => [...f.contentDocument.querySelectorAll(s)];
// tick takes a moment, and says how many ms the test has run. The page's own clock stands still meanwhile.
const dbg = m => console.log('[DEBUG-hang] ' + Math.round(performance.now()) + ' ' + m);
const tick = async () => { dbg('tick asked'); const r = await fetch('/tick'); dbg('tick head'); const n = Number(await r.text()); dbg('tick body'); return n; };
const until = async (what, yes) => {
  for (let end; ;) {
    try { const found = yes(); if (found) return found; } catch {}
    const now = await tick();
    end ??= now + %d;
    if (now > end) break;
  }
  const says = f.contentDocument.body.innerText.replace(/\s+/g, ' ').slice(0, 6000);
  throw new Error('it never came to this: ' + what + '; the page says: ' + says);
};
const type = (box, text) => { box.focus(); box.value = text; box.dispatchEvent(new f.contentWindow.Event('input', { bubbles: true })); };
const wrong = [], check = (what, yes) => { if (!yes) wrong.push(what); };
const play = async () => { %s };
f.onload = async () => {
  f.onload = null;
  try { document.body.dataset.result = await play() ?? wrong.join('; '); dbg('script done'); } catch (e) { document.body.dataset.result = [...wrong, e.message].join('; '); }
};
</script>`

// slow is an answer that takes longer, so that a test that fails names it.
const slow = 5 * time.Second

var result = regexp.MustCompile(`data-result="([^"]*)"`)

// Play opens the page h serves at / and runs script, the body of an async
// function. It returns what script returns, or else what its checks found wrong.
//
// Script has the frame f, $ and $$ to select in it, wait(ms), until(what, test),
// type(box, text) and check(what, isRight). Call Play before a test changes HOME,
// where a downloaded browser is.
func Play(t *testing.T, script string, serve func() http.Handler) string {
	t.Helper()
	bin := Find(t)
	h, opened := serve(), time.Now()
	dbg := debugStart(t) // [DEBUG-hang]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer dbg.ask(r)() // [DEBUG-hang]
		switch r.URL.Path {
		case "/drive":
			fmt.Fprintf(w, stage, machine.Patience.Milliseconds(), script)
		case "/tick":
			time.Sleep(20 * time.Millisecond)
			fmt.Fprint(w, time.Since(opened).Milliseconds())
		default:
			// No timer of the page runs while one of its answers is due, so a slow one holds up
			// more than what it brings.
			began := time.Now()
			h.ServeHTTP(w, r)
			if took := time.Since(began); took > slow {
				t.Logf("the answer to %s %s took %.1f s", r.Method, r.URL.Path, took.Seconds())
			}
		}
	}))
	defer srv.Close()
	out := Dump(t, bin, srv.URL+"/drive")
	said := result.FindStringSubmatch(out)
	if said == nil {
		t.Fatalf("the script did not finish: %s", out)
	}
	return html.UnescapeString(said[1])
}

// Dump opens url in the browser bin, which Find returned, and returns the page as it
// is once nothing happens on it any more.
func Dump(t *testing.T, bin, url string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*machine.Patience)
	defer cancel()
	// Under a virtual clock wait costs no real time. The clock stands still while
	// an answer is due, so until, which asks for one, waits in real time.
	// On Windows it says why it failed only when told to log.
	dbg := debugNow.Load()
	cmd := exec.CommandContext(ctx, bin, append(dbg.flags(), "--disable-gpu", "--no-sandbox", "--enable-logging=stderr", "--user-data-dir="+t.TempDir(),
		"--dump-dom", "--virtual-time-budget=60000", url)...)
	defer dbg.watch(cmd)()
	var said bytes.Buffer
	cmd.Stderr = &said
	began := time.Now()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("running %s: %v after %.1f s: %s", bin, err, time.Since(began).Seconds(), said.String())
	}
	return string(out)
}
