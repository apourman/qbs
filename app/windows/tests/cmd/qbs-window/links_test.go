//go:build windows

package main_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"

	"github.com/apourman/qbs/app/windows/links/domain"
	"github.com/apourman/qbs/app/windows/links/presentation"
	"github.com/apourman/qbs/app/windows/links/usecases"
)

// A test must not open the browser of whoever runs it. So what may open a link is tried in a
// window of this test program, which has the same links and notes what they open.

const noting = "noting-window.exe"

// notes is a browser that only writes down what it is given.
type notes struct{ folder string }

func (n notes) Open(link domain.Link) error {
	file, err := os.OpenFile(filepath.Join(n.folder, "opened"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(string(link) + "\n")
	return err
}

// init is the window that notes: noting-window.exe <address> <class of its window>.
func init() {
	if filepath.Base(os.Args[0]) != noting {
		return
	}
	runtime.LockOSThread()
	folder := os.Getenv("QBS_STAND_IN")
	links := presentation.NewLinks(usecases.NewOpenLinkUseCase(notes{folder}))
	app := application.New(links.Options(application.Options{Name: "qbs", Windows: application.WindowsOptions{WndClass: os.Args[2], WebviewUserDataPath: filepath.Join(folder, "webview")}}))
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "qbs", HTML: "<p>"})
	links.Watch(window)
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { _ = notes{folder}.Open("/wails-listens") })
	open := sync.OnceFunc(func() { window.SetURL(os.Args[1]) })
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) { open() })
	if app.Run() != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// linked is a machine whose qbs has a home page with links, beside another site.
type linked struct {
	*machine
	address string
}

// A page finds the other site as OTHER, and tells the stand-in of qbs what it sees.
const (
	telling = `<!doctype html><title>stand-in</title><script>
const tell = what => fetch('/tell?' + what, {method: 'POST', mode: 'no-cors'});
alert = what => tell('says=' + encodeURIComponent(what));
const follow = (to, rest = {}) => { const a = Object.assign(document.createElement('a'), {href: to, ...rest}); document.body.append(a); a.click(); };
</script><body>`
	// It asks for a link as qbs's page does, and Wails for a new title and to listen to it.
	artifact = telling + `<img src="/files/picture.svg" onload="tell('picture=' + naturalWidth)"><script>
for (const mode of ['cors', 'no-cors']) fetch('http://wails.localhost/', {method: 'POST', mode, body: 'OTHER/asks'}).catch(() => {});
try { chrome.webview.postMessage('wails:runtime:ready'); } catch {}
fetch('http://wails.localhost/wails/runtime', {method: 'POST', mode: 'no-cors', body: JSON.stringify({object: 6, method: 34, args: {title: 'taken'}})})
  .catch(() => {}).finally(() => tell('tried'));
if (location.search) { window.open('OTHER/opens', '_self'); follow('OTHER/link'); }
</script>`
	goingBack = `addEventListener('load', () => document.querySelector('button').click())`
)

func newLinked(t *testing.T, home string) *linked {
	t.Helper()
	m := &linked{machine: newMachine(t)}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<script>fetch('"+strings.TrimSuffix(m.address, "/?ticket=1")+"/tell?other-site', {method: 'POST', mode: 'no-cors'})</script>")
	}))
	t.Cleanup(other.Close)
	pages := map[string]string{
		"/":                  telling + home,
		"/board":             telling + `<script>tell('board')</script>`,
		"/files/note":        telling + `A note<script>` + goingBack + `</script>`,
		"/files/drawing.svg": `<svg xmlns="http://www.w3.org/2000/svg"><script>` + goingBack + `</script></svg>`,
		"/files/page.html":   artifact,
		"/files/picture.svg": `<svg xmlns="http://www.w3.org/2000/svg" width="7" height="7"/>`,
	}
	qbs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.lock.Lock()
		m.seen = append(m.seen, r.Method+" "+r.URL.String())
		m.lock.Unlock()
		if strings.HasPrefix(r.URL.Path, "/files/") { // as qbs serves the user's own files
			w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox")
		}
		if r.URL.Path == "/leads" {
			http.Redirect(w, r, other.URL+"/led", http.StatusSeeOther)
			return
		}
		if r.URL.Query().Get("ticket") == "2" { // as qbs lets a browser in
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			return
		}
		kind := "text/html"
		if strings.HasSuffix(r.URL.Path, ".svg") {
			kind = "image/svg+xml"
		}
		w.Header().Set("Content-Type", kind)
		_, _ = io.WriteString(w, strings.ReplaceAll(pages[r.URL.Path], "OTHER", other.URL))
	}))
	t.Cleanup(qbs.Close)
	m.address = qbs.URL + "/?ticket=1"
	m.answer("1", m.address, "")
	return m
}

// startNoting opens qbs in the window that notes the links it opens.
func (m *linked) startNoting() {
	m.Helper()
	program := filepath.Join(m.folder, noting)
	self, err := os.ReadFile(os.Args[0])
	if err == nil {
		err = os.WriteFile(program, self, 0o700)
	}
	if err != nil {
		m.Fatal(err)
	}
	cmd := exec.Command(program, m.address, m.place.ID())
	cmd.Env = append(os.Environ(), "QBS_STAND_IN="+m.folder)
	if err := cmd.Start(); err != nil {
		m.Fatal(err)
	}
	m.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
}

// noted lists the links that were opened, sorted and without the site.
func (m *linked) noted() []string {
	opened, _ := os.ReadFile(filepath.Join(m.folder, "opened"))
	links := strings.Fields(string(opened))
	for i, link := range links {
		links[i] = link[max(strings.LastIndex(link, "/"), 0):]
	}
	slices.Sort(links)
	return links
}

// staysAway looks that neither the window, nor another one, nor a browser showed the other
// site. WebView2 may ask a site for a page that it then does not show.
func (m *linked) staysAway() {
	m.Helper()
	time.Sleep(time.Second)
	for _, told := range m.told() {
		if strings.Contains(told, "other-site") {
			m.Errorf("the other site was shown: %q", m.told())
		}
	}
}

func TestLinksToOtherSitesOpenInTheUsersBrowser(t *testing.T) {
	m := newLinked(t, `<script>
follow('OTHER/link?a=1&b=2', {target: '_blank', rel: 'noopener'});
follow('OTHER/plain');
document.body.lastChild.dispatchEvent(new MouseEvent('auxclick', {button: 1, bubbles: true, cancelable: true}));
window.open('OTHER/code', '_blank', 'noopener');
follow('file:///C:/Windows/System32/calc.exe', {target: '_blank'});
follow('mailto:me@example.com');
window.open('ms-settings:privacy');
follow('https://not a site/', {target: '_blank'});
follow('OTHER/50%?a%20b=%OS%', {target: '_blank'});
setTimeout(() => follow('/board'), 1000);
</script>`)
	m.startNoting()
	m.shows("board")
	m.staysAway()
	if got, want := m.noted(), []string{"/50%25?a%20b=%25OS%25", "/code", "/link?a=1&b=2", "/plain", "/plain"}; !slices.Equal(got, want) {
		t.Errorf("the browser was given %q, not %q", got, want)
	}
	for _, refused := range []string{"calc.exe", "me%40example.com", "ms-settings", "not%2520a%2520site"} {
		if told := m.told(); !slices.ContainsFunc(told, func(one string) bool { return strings.Contains(one, "says=") && strings.Contains(one, refused) }) {
			t.Errorf("nobody was told that %s was refused: %q", refused, told)
		}
	}
}

func TestLinksWithinQbsStayInTheWindow(t *testing.T) {
	m := newLinked(t, `<script>
const files = ['/files/note', '/files/drawing.svg'];
addEventListener('pageshow', () => {
  const next = files[sessionStorage.at ??= 0];
  if (!next) return tell('came-back');
  sessionStorage.at++;
  setTimeout(() => follow(next, {target: '_blank', rel: 'noopener'}));
});
</script>`)
	m.startNoting()
	m.shows("came-back") // from each file, by the button that the window adds
	if told := m.told(); !slices.Contains(told, "GET /files/note") || !slices.Contains(told, "GET /files/drawing.svg") {
		t.Errorf("not every file was shown: %q", told)
	}
}

func TestTheWindowStaysOnQbs(t *testing.T) {
	m := newLinked(t, `<form action="OTHER/sends"></form><form action="OTHER/posts" method="post"></form><script>
const steps = [() => { location.href = 'OTHER/goes'; }, () => document.forms[0].submit(), () => document.forms[1].submit(),
  () => { location.href = '/leads'; }, () => { location.href = '/board'; }];
steps.forEach((step, i) => setTimeout(step, 500 * i));
</script>`)
	m.startNoting()
	m.shows("board")
	m.staysAway()
	if got, want := m.noted(), []string{"/goes", "/sends?"}; !slices.Equal(got, want) {
		t.Errorf("the browser was given %q, not %q", got, want)
	}
}

// After an update qbs starts anew at the same address, and its page moves itself there.
func TestTheWindowStaysOnQbsWhenItsPageMovesToANewAddress(t *testing.T) {
	m := newLinked(t, `<script>
setTimeout(() => { const to = new URL('/board', location.href); to.searchParams.set('ticket', '2'); location.replace(to); }, 500);
</script>`)
	m.startNoting()
	m.shows("board")
	m.staysAway()
	if told := m.told(); !slices.Contains(told, "GET /board?ticket=2") || !slices.Contains(told, "GET /board") {
		t.Errorf("it moved there by another way: %q", told)
	}
	if got := m.noted(); len(got) != 0 {
		t.Errorf("the browser was given %q", got)
	}
	if shown := m.windows(); len(shown) != 1 || w32.GetWindowText(shown[0]) != "qbs" {
		t.Errorf("%d windows, or one not named qbs", len(shown))
	}
}

func TestAnArtifactPageShowsItsPicturesAndOpensNothing(t *testing.T) {
	for name, opens := range map[string]string{
		"in a window of WebView2":      `window.open('/files/page.html', '_blank', 'noopener')`,
		"when it gets into the window": `location.href = '/files/page.html?inside'`,
	} {
		t.Run(name, func(t *testing.T) {
			m := newLinked(t, `<script>`+opens+`</script>`)
			m.startNoting()
			m.shows("picture=7")
			m.shows("tried")
			m.staysAway()
			if got := m.noted(); len(got) != 0 {
				t.Errorf("it had the browser open %q", got)
			}
			if title := w32.GetWindowText(m.windows()[0]); title != "qbs" {
				t.Errorf("it named the window %q", title)
			}
		})
	}
}
