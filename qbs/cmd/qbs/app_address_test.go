package main

// These need what only package main has: an address of their choosing for the app to
// serve at. The real program serves at its usual port, which a test cannot own.
// docs/adr/0001-project-structure.md names them.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/qbs/overview/data"
	overviewdomain "github.com/apourman/qbs/qbs/overview/domain"
	"github.com/apourman/qbs/qbs/tests/machine"
)

// TestMain keeps every test here from the Forgejo on this computer.
func TestMain(m *testing.M) {
	usualForgejo = ""
	os.Exit(m.Run())
}

// running is a qbs app that a test started.
type running struct {
	t       *testing.T
	address string
	// opened is the address it printed.
	opened string
	stop   func()
}

// start runs qbs app for folder at address, as from a terminal.
func start(t *testing.T, folder, address string) *running {
	t.Helper()
	c := commands()
	c.Overview = overviewCommands(c.InitWorkspace, c.Backlog.FindBacklog, address)
	read, write := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- c.Overview.Run([]string{folder}, func() (string, error) { return folder, nil }, write)
		write.Close()
	}()
	line, err := bufio.NewReader(read).ReadString('\n')
	if err != nil {
		t.Fatalf("it said %q: %v, %v", line, err, <-done)
	}
	go func() { _, _ = io.Copy(io.Discard, read) }()
	r := &running{t: t, opened: regexp.MustCompile(`http://\S+`).FindString(line)}
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(strings.SplitN(r.opened, "/?", 2)[0], "http://"))
	r.address = "127.0.0.1:" + port
	stopped := false
	r.stop = func() {
		if stopped {
			return
		}
		stopped = true
		if err := (overviewfiles.Instances{Key: appKey}).Stop(port); err != nil {
			t.Error("stop:", err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(r.stop)
	return r
}

// browser is a new one, with no cookies. Like a real one it takes any name that
// ends in .localhost for this computer.
func (r *running) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", r.address)
	}}}
}

// get returns the status, text and final address of path in b.
func (r *running) get(b *http.Client, path string) (int, string, string) {
	r.t.Helper()
	if strings.HasPrefix(path, "/") {
		_, port, _ := net.SplitHostPort(r.address)
		path = "http://qbs.localhost:" + port + path
	}
	req, err := http.NewRequest("GET", path, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	req.Header.Set("Accept", "text/html,*/*")
	res, err := b.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body), res.Request.URL.String()
}

// icon is the qbs icon of a computer where another program holds the usual address.
type icon struct {
	t       *testing.T
	address string
	opened  string // what the browser was started with
	ended   chan error
	running int
}

func newIcon(t *testing.T) *icon {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "")
	other := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(other.Close)
	i := &icon{t: t, address: other.Listener.Addr().String(), opened: machine.Program(t, bin, "google-chrome", "", ""), ended: make(chan error, 10)}
	t.Cleanup(func() {
		for port := range i.ports() {
			if err := stopApp(port); err != nil {
				t.Error(err)
			}
		}
		for ; i.running > 0; i.running-- {
			i.end()
		}
	})
	return i
}

// click runs what the icon runs.
func (i *icon) click(folder string) {
	c := commands()
	c.Overview = overviewCommands(c.InitWorkspace, c.Backlog.FindBacklog, i.address)
	i.running++
	go func() {
		i.ended <- c.Overview.Run([]string{"--window", folder}, func() (string, error) { return folder, nil }, io.Discard)
	}()
}

// end waits for one of the clicks to end.
func (i *icon) end() {
	i.t.Helper()
	select {
	case err := <-i.ended:
		if err != nil {
			i.t.Error(err)
		}
	case <-time.After(10 * time.Second):
		i.t.Error("a qbs is still running")
	}
}

// ports returns how many windows each port was opened in.
func (i *icon) ports() map[string]int {
	text, _ := os.ReadFile(i.opened)
	ports := map[string]int{}
	for _, at := range regexp.MustCompile(`qbs\.localhost:(\d+)/\?ticket=`).FindAllStringSubmatch(string(text), -1) {
		ports[at[1]]++
	}
	return ports
}

// shows waits until n windows are open, and wants them on servers apps.
func (i *icon) shows(windows, servers int) {
	i.t.Helper()
	machine.Eventually(i.t, i.opened, windows)
	for ; i.running > servers; i.running-- {
		i.end()
	}
	if got := i.ports(); len(got) != servers {
		i.t.Errorf("windows on %v, want %d server", got, servers)
	}
}

func stopApp(port string) error {
	return overviewfiles.Instances{Key: appKey}.Stop(port)
}

func TestAppLetsInOnlyTheBrowserItOpened(t *testing.T) {
	folder := machine.Projects(t, map[string]string{
		"one/.backlog/items/001-a.md":        "---\ntitle: Secret plan\nstatus: open\n---\n",
		"one/.artifacts/ui/mock.html":        "<title>Mock</title><img src=pic.png>",
		"one/.artifacts/ui/pic.png":          "a picture",
		"one/.specs/x/spec.md":               "# Spec",
		"two/.artifacts/ui/mock.html":        "<title>Other</title>",
		"one/.artifacts/ui/with space/x.txt": "text",
	})
	home := t.TempDir()
	t.Setenv("HOME", home)
	app := start(t, folder, "127.0.0.1:0")

	stranger := app.browser()
	for _, path := range []string{"/", "/api/overview", "/api/setup", "/api/app", "/p/one/", "/p/one/api/items", "/files/one/artifacts/ui/mock.html", "/ui.css", "/?ticket=made.up.one"} {
		if status, body, _ := app.get(stranger, path); status != http.StatusForbidden || strings.Contains(body, "Secret") || strings.Contains(body, folder) {
			t.Errorf("a stranger got %s: %d %.200s", path, status, body)
		}
	}
	for _, path := range []string{"/api/projects", "/api/stop", "/p/one/api/items"} {
		res, err := stranger.Post("http://qbs.localhost"+path, "application/json", strings.NewReader(`{"name":"x","about":"y","title":"z"}`))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("a stranger could POST %s: %d", path, res.StatusCode)
		}
	}
	if _, body, _ := app.get(stranger, "/"); !strings.Contains(body, "qbs app") || !strings.Contains(body, "<html") {
		t.Errorf("a stranger is not told how to open qbs: %s", body)
	}

	mine := app.browser()
	status, body, at := app.get(mine, app.opened)
	if status != http.StatusOK || !strings.Contains(body, "<title>qbs</title>") || strings.Contains(at, "ticket") {
		t.Fatalf("opened %s: %d at %s", app.opened, status, at)
	}
	for _, path := range []string{"/api/overview", "/p/one/", "/ui.css", "/files/one/artifacts/ui/pic.png"} {
		if status, body, _ := app.get(mine, path); status != http.StatusOK {
			t.Errorf("%s = %d %s", path, status, body)
		}
	}
	if status, _, _ := app.get(app.browser(), app.opened); status != http.StatusForbidden {
		t.Errorf("the same ticket let in a second browser: %d", status)
	}
	if status, _, at := app.get(mine, app.opened); status != http.StatusOK || strings.Contains(at, "ticket") {
		t.Errorf("reloading the opened address: %d at %s", status, at)
	}
	// An address typed by hand leads to the name that has the pass.
	_, port, _ := net.SplitHostPort(app.address)
	if status, _, at := app.get(mine, "http://localhost:"+port+"/?project=one"); status != http.StatusOK || at != "http://qbs.localhost:"+port+"/?project=one" {
		t.Errorf("localhost led to %d at %s", status, at)
	}

	// An artifact page has an origin of its own, so its pictures come without the
	// pass. Its address lets them in, and nothing of another project.
	_, body, at = app.get(mine, "/files/one/artifacts/ui/mock.html")
	if !strings.Contains(body, "Mock") || !strings.HasSuffix(at, "/one/artifacts/ui/mock.html") {
		t.Fatalf("the artifact page: %s at %s", body, at)
	}
	base := strings.TrimSuffix(at, "one/artifacts/ui/mock.html")
	for path, want := range map[string]int{
		base + "one/artifacts/ui/pic.png": 200, base + "one/artifacts/ui/with%20space/x.txt": 200, base + "two/artifacts/ui/mock.html": 403,
		base + "one/../two/artifacts/ui/mock.html": 403, base + "one/..%2Ftwo/artifacts/ui/mock.html": 403, strings.Replace(base, "/open/", "/open/x", 1) + "one/artifacts/ui/pic.png": 403,
	} {
		if status, body, _ := app.get(stranger, path); status != want || strings.Contains(body, "Other") {
			t.Errorf("a picture without the pass: %s = %d, want %d", path, status, want)
		}
	}

	// What Claude remembers is not a page's to show, and a link from an artifact to
	// another folder needs the pass.
	for path, want := range map[string]int{base + "one/memory/x.md": 403, base + "one/specs/x/spec.md": 403} {
		if status, _, _ := app.get(stranger, path); status != want {
			t.Errorf("%s without the pass = %d, want %d", path, status, want)
		}
	}
	if status, body, _ := app.get(mine, base+"one/specs/x/spec.md"); status != http.StatusOK || !strings.Contains(body, "Spec") {
		t.Errorf("a link from an artifact to a spec = %d %s", status, body)
	}

	// The key is only the user's to read, and is never shown.
	path := filepath.Join(home, ".config", "qbs", "app-key")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := os.ReadFile(path)
	if info.Mode().Perm() != 0o600 || len(strings.TrimSpace(string(key))) < 32 || strings.Contains(app.opened, strings.TrimSpace(string(key))) {
		t.Errorf("the key file is %v with %d bytes", info.Mode(), len(key))
	}

	// What was handed out is no use once qbs starts again: while it was away,
	// another program could have taken its port and been sent it.
	address := app.address
	_, port, _ = net.SplitHostPort(address)
	unused := "/?ticket=" + overviewdomain.Key(strings.TrimSpace(string(key))).Ticket(port, time.Now())
	app.stop()
	time.Sleep(1100 * time.Millisecond) // tickets count in whole seconds
	again := start(t, folder, address)
	for what, path := range map[string]string{"the pass": "/api/overview", "an unused ticket": unused, "an artifact's address": base + "one/artifacts/ui/pic.png"} {
		if status, _, _ := again.get(mine, path); status != http.StatusForbidden {
			t.Errorf("%s from before a restart = %d", what, status)
		}
	}
	if status, _, _ := again.get(mine, again.opened); status != http.StatusOK {
		t.Errorf("opening it again = %d", status)
	}
	again.stop()

	// A key others could read is not one any more.
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	third := start(t, folder, address)
	stolen := overviewdomain.Key(strings.TrimSpace(string(key))).Ticket(port, time.Now())
	if status, _, _ := third.get(third.browser(), "/?ticket="+stolen); status != http.StatusForbidden {
		t.Errorf("a ticket signed with a key others could read = %d", status)
	}
	if now, _ := os.ReadFile(path); string(now) == string(key) {
		t.Error("the key others could read is still in use")
	}
}

// A browser takes a name under localhost for ::1 as well as 127.0.0.1, so another
// user's program at the one qbs does not hold would be sent the ticket.
func TestAppHoldsBothAddressesOfItsPort(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	t.Setenv("HOME", t.TempDir())
	port := ""
	for range 20 { // until one is free at both
		first, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_, at, _ := net.SplitHostPort(first.Addr().String())
		second, err := net.Listen("tcp6", "[::1]:"+at)
		first.Close()
		if err == nil {
			second.Close()
			port = at
			break
		}
	}
	if port == "" {
		t.Skip("no ::1 here")
	}
	app := start(t, folder, "127.0.0.1:"+port)
	if app.address != "127.0.0.1:"+port {
		t.Fatalf("it took %s, want port %s", app.address, port)
	}
	res, err := http.Get("http://[::1]:" + port + "/api/overview")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("::1 = %d", res.StatusCode)
	}
	app.stop()

	taken, err := net.Listen("tcp6", "[::1]:"+port)
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	if elsewhere := start(t, folder, "127.0.0.1:"+port); elsewhere.address == "127.0.0.1:"+port {
		t.Error("it uses a port whose other address belongs to another program")
	}
}

func TestIconUsesOneAppWhenAnotherProgramHasTheUsualAddress(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	t.Run("one click after the other", func(t *testing.T) {
		i := newIcon(t)
		i.click(folder)
		i.shows(1, 1)
		i.click(folder)
		i.shows(2, 1)
		// The same folder by another name.
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(folder, link); err != nil {
			t.Skip("no links here: ", err)
		}
		i.click(link)
		i.shows(3, 1)
	})
	t.Run("two clicks at once", func(t *testing.T) {
		i := newIcon(t)
		i.click(folder)
		i.click(folder)
		i.shows(2, 1)
	})
}

func TestIconIgnoresARecordOfNoAppForItsFolder(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	real, err := filepath.EvalSymlinks(folder)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(real))
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, nothing, _ := net.SplitHostPort(free.Addr().String())
	free.Close()
	for name, port := range map[string]func(i *icon) string{
		"nothing": func(*icon) string { return nothing },
		"another program": func(i *icon) string {
			_, port, _ := net.SplitHostPort(i.address)
			return port
		},
		"another folder": func(i *icon) string {
			i.click(machine.Projects(t, map[string]string{"two/.specs/x/spec.md": "# X"}))
			i.shows(1, 1)
			for port := range i.ports() {
				return port
			}
			return ""
		},
		"no port at all": func(*icon) string { return "80@example.com" },
	} {
		t.Run(name, func(t *testing.T) {
			i := newIcon(t)
			recorded := port(i)
			before := i.running
			record := filepath.Join(os.Getenv("HOME"), ".config", "qbs", "apps", hex.EncodeToString(hash[:]))
			if err := os.MkdirAll(filepath.Dir(record), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(record, []byte(recorded+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			i.click(folder)
			i.shows(before+1, before+1)
			now, err := os.ReadFile(record)
			if port := strings.TrimSpace(string(now)); err != nil || port == recorded || i.ports()[port] != 1 {
				t.Errorf("the record says %q, %v, and windows are on %v", now, err, i.ports())
			}
			if info, err := os.Stat(record); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("the record is %v, %v", info, err)
			}
		})
	}
}

func TestAppWindowReusesTheAppThatRuns(t *testing.T) {
	folder, bin := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"}), t.TempDir()
	t.Setenv("HOME", t.TempDir())
	opened := machine.Program(t, bin, "google-chrome", "", "")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "")
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := free.Addr().String()
	free.Close()
	c := commands()
	c.Overview = overviewCommands(c.InitWorkspace, c.Backlog.FindBacklog, address)
	cwd := func() (string, error) { return folder, nil }
	run := func() chan error {
		done := make(chan error, 1)
		go func() { done <- c.Overview.Run([]string{"--window", folder}, cwd, io.Discard) }()
		return done
	}
	ends := func(what string, done chan error) {
		t.Helper()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s: %v", what, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s is still running", what)
		}
	}
	_, port, _ := net.SplitHostPort(address)
	// Each window gets a ticket of its own.
	window := regexp.MustCompile(`^(--app=http://qbs\.localhost:` + port + `/\?ticket=[\w.-]+\n)+$`)
	windows := func(text string) int {
		if !window.MatchString(text) {
			t.Errorf("opened %q", text)
		}
		lines := strings.Fields(text)
		slices.Sort(lines)
		return len(slices.Compact(lines))
	}

	first := run()
	if got := machine.Eventually(t, opened, 1); windows(got) != 1 {
		t.Fatalf("opened %q", got)
	}
	ends("a second start", run())
	// Windows drops what a program started from an icon asks for when that program
	// ends first, so the window is asked for by now.
	if got, _ := os.ReadFile(opened); windows(string(got)) != 2 {
		t.Errorf("a second start ended after opening %q", got)
	}

	// After an update the old one makes way for the new.
	at, _ := os.Executable()
	info, err := os.Stat(at)
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(at, later, later); err != nil {
		t.Skip("cannot change when the program was built: ", err)
	}
	third := run()
	ends("the old one", first)
	machine.Eventually(t, opened, 3)
	if err := os.Chtimes(at, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}

	if err := (overviewfiles.Instances{Key: appKey}).Stop(port); err != nil {
		t.Error(err)
	}
	ends("the new one", third)
}
