//go:build windows

package main_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// linked is a machine whose qbs has pages of its own, beside another site.
type linked struct {
	*machine
	qbs, other string // their addresses

	lock    sync.Mutex
	visited []string // what a web view asked the other site for
}

// The pages reach a page's own script as OTHER, and tell the stand-in of qbs what they see.
const (
	telling = `<!doctype html><title>stand-in</title><script>
const tell = what => fetch('/tell?' + what, {method: 'POST', mode: 'no-cors'});
const follow = (to, rest = {}) => { const a = Object.assign(document.createElement('a'), {href: to, ...rest}); document.body.append(a); a.click(); };
</script><body>`
	// It tries all it can to have something opened: first as qbs's page would, then by
	// itself, and then through Wails.
	hostile = telling + `<img src="/files/picture.svg" onload="tell('picture=' + naturalWidth)"><script>
follow('OTHER/artifact-link');
location.href = 'OTHER/artifact-goes';
for (const word of ['', 'open ', 'WORD']) try { chrome.webview.postMessage(word + 'OTHER/artifact-asks'); } catch {}
fetch('http://wails.localhost/wails/runtime', {method: 'POST', mode: 'no-cors', body: JSON.stringify({object: 9, method: 0, args: {url: 'OTHER/artifact-runtime'}})})
  .catch(() => {}).finally(() => tell('tried'));
</script>`
)

func newLinked(t *testing.T, home string) *linked {
	t.Helper()
	m := &linked{machine: newMachine(t)}
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		m.lock.Lock()
		defer m.lock.Unlock()
		m.visited = append(m.visited, r.URL.String())
	}))
	t.Cleanup(other.Close)
	m.other = other.URL
	qbs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]string{"/": telling + home, "/board": telling + `<script>tell('board')</script>`, "/files/page.html": hostile,
			"/files/picture.svg": `<svg xmlns="http://www.w3.org/2000/svg" width="7" height="7"/>`}[r.URL.Path]
		if strings.HasPrefix(r.URL.Path, "/files/") { // as qbs serves the user's own files
			w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox")
		}
		w.Header().Set("Content-Type", map[bool]string{true: "image/svg+xml", false: "text/html"}[strings.HasSuffix(r.URL.Path, ".svg")])
		_, _ = io.WriteString(w, strings.ReplaceAll(body, "OTHER", m.other))
		m.machine.lock.Lock()
		defer m.machine.lock.Unlock()
		m.seen = append(m.seen, r.Method+" "+r.URL.String())
	}))
	t.Cleanup(qbs.Close)
	m.qbs = qbs.URL
	m.answer("1", m.qbs+"/?ticket=1", "")

	self, err := os.ReadFile(os.Args[0])
	if err == nil { // in the place of the program that opens the user's browser
		err = os.WriteFile(filepath.Join(m.folder, "rundll32.exe"), self, 0o700)
	}
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// opened lists what the user's browser was given, sorted.
func (m *linked) opened() (links []string) {
	asked, _ := filepath.Glob(filepath.Join(m.folder, "asked-*"))
	for _, one := range asked {
		line, _ := os.ReadFile(one)
		if _, link, ok := strings.Cut(string(line), "FileProtocolHandler "); ok {
			links = append(links, strings.TrimPrefix(link, m.other))
		}
	}
	slices.Sort(links)
	return links
}

// opens waits until the user's browser was given just these, and looks that no web view
// went to the other site.
func (m *linked) opens(want ...string) {
	m.Helper()
	within(m.T, 20*time.Second, "the browser to be given "+strings.Join(want, " "), func() bool { return len(m.opened()) >= len(want) })
	time.Sleep(time.Second) // for one too many to show
	if got := m.opened(); !slices.Equal(got, want) {
		m.Errorf("the browser was given %q, not %q", got, want)
	}
	m.lock.Lock()
	defer m.lock.Unlock()
	if len(m.visited) != 0 {
		m.Errorf("a web view went to the other site: %q", m.visited)
	}
}

func TestLinksToOtherSitesOpenInTheUsersBrowser(t *testing.T) {
	m := newLinked(t, `<script>
follow('OTHER/link?a=1&b=2', {target: '_blank', rel: 'noopener'});
follow('OTHER/plain');
window.open('OTHER/code', '_blank', 'noopener');
document.body.lastChild.dispatchEvent(new MouseEvent('auxclick', {button: 1, bubbles: true, cancelable: true}));
follow('file:///C:/Windows/System32/calc.exe', {target: '_blank'});
follow('mailto:me@example.com');
window.open('ms-settings:privacy');
follow('/board');
</script>`)
	m.start()
	m.shows("board")
	m.opens("/code", "/link?a=1&b=2", "/plain", "/plain")
}

func TestTheWindowStaysOnQbs(t *testing.T) {
	m := newLinked(t, `<script>
location.href = 'OTHER/goes';
setTimeout(() => { tell('still here'); document.body.append(Object.assign(document.createElement('form'), {action: 'OTHER/sends'})); document.forms[0].submit(); }, 1000);
setTimeout(() => location.href = '/board', 2000);
</script>`)
	m.start()
	m.shows("board")
	m.opens()
}

func TestAnArtifactPageShowsItsPicturesAndOpensNothing(t *testing.T) {
	for name, opens := range map[string]string{
		"in a window of WebView2":      `window.open('/files/page.html', '_blank', 'noopener')`,
		"when it gets into the window": `location.href = '/files/page.html'`,
	} {
		t.Run(name, func(t *testing.T) {
			m := newLinked(t, `<script>`+opens+`</script>`)
			m.start()
			m.shows("picture=7")
			m.shows("tried")
			time.Sleep(time.Second)
			if got := m.opened(); len(got) != 0 {
				t.Errorf("it had the browser open %q", got)
			}
		})
	}
}
