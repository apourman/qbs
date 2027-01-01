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
	"slices"
	"strings"
	"sync"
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
const tick = async () => Number(await (await fetch('/tick')).text());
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
  try { document.body.dataset.result = await play() ?? wrong.join('; '); } catch (e) { document.body.dataset.result = [...wrong, e.message].join('; '); }
};
</script>`

// slow is an answer that takes longer, so that a test that fails names it.
const slow = 5 * time.Second

// waits has what a page asked for, to say why it did not end.
type waits struct {
	mu  sync.Mutex
	due map[*http.Request]time.Time
	// last is when it last asked, or got an answer.
	last time.Time
}

// during returns h, whose answers are due until they are all given.
func (w *waits) during(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		w.last = time.Now()
		w.due[r] = w.last
		w.mu.Unlock()
		defer func() {
			w.mu.Lock()
			w.last = time.Now()
			delete(w.due, r)
			w.mu.Unlock()
		}()
		h(rw, r)
	})
}

// why tells a server that owes an answer from a browser that stands still, and both from a
// script that waits for what never comes.
func (w *waits) why() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var due []string
	for r, since := range w.due {
		if took := time.Since(since); took > slow {
			due = append(due, fmt.Sprintf("%s %s for %.1f s", r.Method, r.URL.Path, took.Seconds()))
		}
	}
	slices.Sort(due)
	switch quiet := time.Since(w.last); {
	case len(due) > 0:
		return "these answers were still due: " + strings.Join(due, ", ")
	case quiet > slow:
		return fmt.Sprintf("no answer was due, and nothing was asked or answered in the last %.1f s: the browser stood still, not qbs", quiet.Seconds())
	}
	return "no answer was due, and it still asked for more: the script waits for what never comes"
}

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
	h, opened, asked := serve(), time.Now(), &waits{due: map[*http.Request]time.Time{}, last: time.Now()}
	srv := httptest.NewServer(asked.during(func(w http.ResponseWriter, r *http.Request) {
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
	out := dump(t, bin, srv.URL+"/drive", asked.why)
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
	return dump(t, bin, url, func() string { return "the page did not end" })
}

// dump is Dump, which says why when the browser does not end.
func dump(t *testing.T, bin, url string, why func() string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*machine.Patience)
	defer cancel()
	// Under a virtual clock wait costs no real time. The clock stands still while
	// an answer is due, so until, which asks for one, waits in real time.
	// On Windows it says why it failed only when told to log.
	// Each frame is finished before the next one begins. Begun earlier, as Chrome does, the page
	// and the thread that draws it waited for each other for ever at times, when a page scrolled
	// just after the browser started and the clock stood still: in 1 of 25 starts on a busy
	// computer, with every answer given. (Without that thread, a page gets no frames here at all.)
	cmd := exec.CommandContext(ctx, bin, "--disable-gpu", "--run-all-compositor-stages-before-draw", "--no-sandbox", "--enable-logging=stderr", "--user-data-dir="+t.TempDir(),
		"--dump-dom", "--virtual-time-budget=60000", url)
	var said bytes.Buffer
	cmd.Stderr = &said
	// Asked before it is killed, since no answer is due to a browser that is gone.
	stuck := ""
	cmd.Cancel = func() error {
		stuck = why() + ": "
		return cmd.Process.Kill()
	}
	began := time.Now()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("running %s: %v after %.1f s: %s%s", bin, err, time.Since(began).Seconds(), stuck, said.String())
	}
	return string(out)
}
